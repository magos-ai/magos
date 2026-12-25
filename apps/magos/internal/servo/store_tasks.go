package servo

import (
	"database/sql"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"uuid"
)

// taskRow is the row of a task in servo.db: what the Servo knows of its folder.
type taskRow struct {
	task       uuid.UUID
	connector  string // "" for a task with no repository
	repository string // "" for a task with no repository
	ended      int64  // when its last session ended, or its folder was made, in Unix ms
	removed    int64  // the days of the setting that removed its folder, and 0 while it is there
}

// task gives the row of the task id, and false when it has none.
func (st *servoStore) task(id uuid.UUID) (taskRow, bool, error) {
	r := taskRow{task: id}
	err := st.db.QueryRow(`SELECT connector, repository, ended, removed FROM tasks WHERE task = ?`, id.String()).
		Scan(&r.connector, &r.repository, &r.ended, &r.removed)
	if errors.Is(err, sql.ErrNoRows) {
		return r, false, nil
	}
	if err != nil {
		return r, false, fmt.Errorf("read the task %v of servo.db: %w", id, err)
	}
	return r, true, nil
}

// saveTask stores the row r, in the place of the row of its task.
func (st *servoStore) saveTask(r taskRow) error {
	return st.write("store the task "+r.task.String(), statement{
		`INSERT OR REPLACE INTO tasks (task, connector, repository, ended, removed) VALUES (?, ?, ?, ?, ?)`,
		[]any{r.task.String(), r.connector, r.repository, r.ended, r.removed},
	})
}

// markPaused notes which tasks are paused at the time at. The days of a task
// that was paused, and is not now, count from at.
func (st *servoStore) markPaused(paused []uuid.UUID, at int64) error {
	// A nil list gives [] too.
	ids, err := json.Marshal(paused)
	if err != nil {
		return fmt.Errorf("encode the paused tasks: %w", err)
	}
	return st.write("store the paused tasks",
		statement{`UPDATE tasks SET paused = 0, ended = ? WHERE paused = 1 AND task NOT IN (SELECT value FROM json_each(?))`,
			[]any{at, string(ids)}},
		statement{`UPDATE tasks SET paused = 1 WHERE paused = 0 AND task IN (SELECT value FROM json_each(?))`, []any{string(ids)}})
}

// finished gives the row of each task whose last session ended at before or
// sooner, that is not paused and that has no run. A folder with no repository can hold the only
// copy of a result, so its task never comes, nor does one whose folder went.
func (st *servoStore) finished(before int64) ([]taskRow, error) {
	rows, err := st.db.Query(`SELECT task, connector, repository, ended FROM tasks
		WHERE repository <> '' AND removed = 0 AND paused = 0 AND ended <= ? AND NOT EXISTS (
			SELECT 1 FROM runs WHERE json_extract(run, '$.start.task') = task
		) ORDER BY ended`, before)
	if err != nil {
		return nil, fmt.Errorf("read the finished tasks of servo.db: %w", err)
	}
	defer rows.Close()
	var out []taskRow
	for rows.Next() {
		var (
			r  taskRow
			id string
		)
		if err = rows.Scan(&id, &r.connector, &r.repository, &r.ended); err != nil {
			return nil, fmt.Errorf("read the finished tasks of servo.db: %w", err)
		}
		if r.task, err = uuid.Parse(id); err != nil {
			return nil, fmt.Errorf("read the finished tasks of servo.db: %w", err)
		}
		out = append(out, r)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("read the finished tasks of servo.db: %w", err)
	}
	return out, nil
}

// removedText says why the folder of a task is not there: the setting of days
// removed it.
func removedText(days int64) string {
	unit := "days"
	if days == 1 {
		unit = "day"
	}
	return fmt.Sprintf("Magos removed the folder of this task, as no step ran in it for %d %s", days, unit)
}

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
	Task       uuid.UUID `db:"task"`
	Connector  string    `db:"connector"`  // "" for a task with no repository
	Repository string    `db:"repository"` // "" for a task with no repository
	Ended      int64     `db:"ended"`      // when its last session ended, or its folder was made, in Unix ms
	Removed    int64     `db:"removed"`    // the days of the setting that removed its folder, and 0 while it is there
}

// task gives the row of the task id, and false when it has none.
func (st *servoStore) task(id uuid.UUID) (taskRow, bool, error) {
	r := taskRow{Task: id}
	err := st.db.Get(&r, `SELECT task, connector, repository, ended, removed FROM tasks WHERE task = ?`, id)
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
	return st.write("store the task "+r.Task.String(), statement{
		`INSERT OR REPLACE INTO tasks (task, connector, repository, ended, removed) VALUES (?, ?, ?, ?, ?)`,
		[]any{r.Task, r.Connector, r.Repository, r.Ended, r.Removed},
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
	var out []taskRow
	err := st.db.Select(&out, `SELECT task, connector, repository, ended, removed FROM tasks
		WHERE repository <> '' AND removed = 0 AND paused = 0 AND ended <= ? AND NOT EXISTS (
			SELECT 1 FROM runs WHERE json_extract(run, '$.start.task') = task
		) ORDER BY ended`, before)
	if err != nil {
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

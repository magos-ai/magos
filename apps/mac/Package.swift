// swift-tools-version: 6.4
import PackageDescription

let package = Package(
  name: "Magos",
  platforms: [.macOS(.v27)],
  dependencies: [
    .package(path: "../../packages/protocol"),
    // The exact version: a move of the pin reads the release notes from it
    // first, as a read for security too (ADR 0012).
    .package(url: "https://github.com/rive-app/rive-ios", exact: "6.31.0"),
  ],
  targets: [
    .executableTarget(
      name: "Magos",
      dependencies: [
        .product(name: "MagosProtocol", package: "protocol"),
        .product(name: "RiveRuntime", package: "rive-ios"),
      ],
      // Links to themes/flame/, each named on its own: a copied folder keeps
      // its links, which then dangle.
      resources: [
        .copy("Characters/flame/manifest.json"),
        .copy("Characters/flame/characters.riv"),
      ],
      // The rpaths of the build point into .build: the unbundled build finds
      // the framework beside it, and Magos.app in Contents/Frameworks.
      linkerSettings: [
        .unsafeFlags([
          "-Xlinker", "-rpath", "-Xlinker", "@executable_path",
          "-Xlinker", "-rpath", "-Xlinker", "@executable_path/../Frameworks",
        ])
      ]),
    .testTarget(
      name: "MagosTests",
      dependencies: [
        "Magos", .product(name: "MagosProtocol", package: "protocol"),
        .product(name: "RiveRuntime", package: "rive-ios"),
      ]),
  ]
)

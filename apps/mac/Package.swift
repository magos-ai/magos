// swift-tools-version: 6.4
import PackageDescription

let package = Package(
  name: "Magos",
  platforms: [.macOS(.v27)],
  dependencies: [
    .package(path: "../../packages/protocol")
  ],
  targets: [
    .executableTarget(
      name: "Magos",
      dependencies: [.product(name: "MagosProtocol", package: "protocol")]),
    .testTarget(
      name: "MagosTests",
      dependencies: ["Magos", .product(name: "MagosProtocol", package: "protocol")]),
  ]
)

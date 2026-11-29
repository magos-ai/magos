// swift-tools-version: 6.4
import PackageDescription

let package = Package(
  name: "MagosProtocol",
  platforms: [.macOS(.v27)],
  products: [
    .library(name: "MagosProtocol", targets: ["MagosProtocol"])
  ],
  targets: [
    .target(name: "MagosProtocol"),
    .testTarget(name: "MagosProtocolTests", dependencies: ["MagosProtocol"]),
  ]
)

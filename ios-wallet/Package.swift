// swift-tools-version: 5.9
import PackageDescription
let package = Package(
    name: "BTCV31WalletCore",
    platforms: [.iOS(.v16), .macOS(.v13)],
    products: [.library(name: "BTCV31WalletCore", targets: ["BTCV31WalletCore"])],
    targets: [
        .target(name: "BTCV31WalletCore"),
        .testTarget(name: "BTCV31WalletCoreTests", dependencies: ["BTCV31WalletCore"])
    ]
)

import SwiftUI

@main
struct MatesParkingApp: App {
    var body: some Scene {
        WindowGroup { ParkView().tint(Color.sign) }
    }
}

extension Color {
    /// The green on Australian parking signs.
    static let sign = Color(red: 0, green: 105 / 255, blue: 62 / 255)
}

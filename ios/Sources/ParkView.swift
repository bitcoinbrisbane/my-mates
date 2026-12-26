import SwiftUI

struct ParkView: View {
    @State private var member: Member?
    @State private var problem: String?
    @State private var busy = false
    @State private var location = ""
    @State private var hours = 2
    private let api = API()

    var body: some View {
        NavigationStack {
            Form {
                if let member {
                    if let parked = member.activeParking {
                        Section("Parked and covered") {
                            LabeledContent("Move your car by", value: parked.moveBy.formatted(date: .omitted, time: .shortened))
                            LabeledContent("Where", value: parked.location)
                            Button("I’ve moved my car") { run { try await api.endParking() } }
                        }
                    } else {
                        Section("Parking here?") {
                            TextField("Street and suburb", text: $location)
                            Stepper("\(hours) hour limit", value: $hours, in: 1...12)
                            Button("Start parking") {
                                run { try await api.startParking(location: location, moveBy: .now.addingTimeInterval(Double(hours) * 3600)) }
                            }
                            .disabled(location.trimmingCharacters(in: .whitespaces).isEmpty)
                        }
                    }
                    Section("Your cover") {
                        LabeledContent("Car", value: member.plate)
                        LabeledContent("Size", value: member.size.capitalized)
                        LabeledContent("Parks left this month", value: "\(member.parksLeft) of \(member.parksPerMonth)")
                    }
                } else if problem == nil {
                    ProgressView()
                }
                if let problem {
                    Section {
                        Text(problem).foregroundStyle(.red)
                        Button("Try again") { run {} }
                    }
                }
            }
            .disabled(busy)
            .navigationTitle("Mates Parking")
            .task { run {} }
        }
    }

    /// Does the action, then loads the member again.
    private func run(_ action: @escaping () async throws -> Void) {
        guard !busy else { return }
        busy = true
        Task {
            defer { busy = false }
            do {
                try await action()
                member = try await api.me()
                problem = nil
            } catch {
                problem = error.localizedDescription
            }
        }
    }
}

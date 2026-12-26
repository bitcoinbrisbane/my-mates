import Foundation

struct ParkingSession: Decodable, Equatable {
    let id: String
    let location: String
    let moveBy: Date
}

struct Member: Decodable, Equatable {
    let plate: String
    let size: String
    let parksPerMonth: Int
    let parksUsed: Int
    let activeParking: ParkingSession?

    var parksLeft: Int { max(0, parksPerMonth - parksUsed) }
}

struct APIError: LocalizedError {
    let message: String
    var errorDescription: String? { message }
}

private struct Body: Encodable { let query: String; let variables: [String: String] }

private struct Reply<D: Decodable>: Decodable { let data: D? }

private struct Problems: Decodable {
    struct Problem: Decodable { let message: String }
    let errors: [Problem]?
}

struct API {
    var url = URL(string: "http://localhost:8080/graphql")!

    func me() async throws -> Member {
        struct Out: Decodable { let me: Member }
        let out: Out = try await send("{ me { plate size parksPerMonth parksUsed activeParking { id location moveBy } } }")
        return out.me
    }

    func startParking(location: String, moveBy: Date) async throws {
        struct Out: Decodable { let startParking: ParkingSession }
        let _: Out = try await send(
            "mutation($l: String!, $m: Time!) { startParking(location: $l, moveBy: $m) { id location moveBy } }",
            ["l": location, "m": moveBy.ISO8601Format()])
    }

    func endParking() async throws {
        struct Out: Decodable { let endParking: ParkingSession }
        let _: Out = try await send("mutation { endParking { id location moveBy } }")
    }

    private func send<T: Decodable>(_ query: String, _ variables: [String: String] = [:]) async throws -> T {
        var request = URLRequest(url: url)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        #if DEBUG
        // Stands in for the passkey until sign-in is built. The server ignores it in production.
        request.setValue("sam", forHTTPHeaderField: "X-Dev-User")
        #endif
        request.httpBody = try JSONEncoder().encode(Body(query: query, variables: variables))
        let (data, _) = try await URLSession.shared.data(for: request)
        return try Self.decode(data)
    }

    static func decode<T: Decodable>(_ data: Data) throws -> T {
        // An error can come with partial data that won't decode, so look for errors first.
        let decoder = JSONDecoder()
        if let first = try decoder.decode(Problems.self, from: data).errors?.first {
            throw APIError(message: first.message)
        }
        // Go sends fractions of a second only when there are some, so accept both forms.
        decoder.dateDecodingStrategy = .custom { d in
            let text = try d.singleValueContainer().decode(String.self)
            if let date = (try? Date(text, strategy: .iso8601))
                ?? (try? Date(text, strategy: Date.ISO8601FormatStyle(includingFractionalSeconds: true))) {
                return date
            }
            throw DecodingError.dataCorrupted(.init(codingPath: d.codingPath, debugDescription: "Not a date: \(text)"))
        }
        guard let out = try decoder.decode(Reply<T>.self, from: data).data else {
            throw APIError(message: "The server sent no data")
        }
        return out
    }
}

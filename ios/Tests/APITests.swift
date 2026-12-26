import XCTest
@testable import MatesParking

final class APITests: XCTestCase {
    private struct Out: Decodable { let me: Member }

    func testReadsBothDateForms() throws {
        for date in ["2026-12-24T16:15:00+10:00", "2026-12-24T06:15:00.123456Z"] {
            let json = #"{"data":{"me":{"plate":"482 MTE","size":"LARGE","parksPerMonth":20,"parksUsed":7,"activeParking":{"id":"park_1","location":"Park Road","moveBy":"\#(date)"}}}}"#
            let out: Out = try API.decode(Data(json.utf8))
            XCTAssertEqual(out.me.parksLeft, 13)
            XCTAssertEqual(try XCTUnwrap(out.me.activeParking).moveBy.timeIntervalSince1970, 1_798_092_900, accuracy: 1)
        }
    }

    func testShowsTheServersMessage() {
        XCTAssertThrowsError(try API.decode(Data(#"{"errors":[{"message":"no parks left this month"}],"data":null}"#.utf8)) as Out) {
            XCTAssertEqual($0.localizedDescription, "no parks left this month")
        }
    }
}

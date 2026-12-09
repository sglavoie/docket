import AppKit
import Carbon
import XCTest
@testable import Docket

final class ShellPreferenceDefaultsTests: XCTestCase {
    private var suite = ""
    private var defaults: UserDefaults!

    override func setUpWithError() throws {
        suite = "tt-tests-\(UUID().uuidString)"
        defaults = try XCTUnwrap(UserDefaults(suiteName: suite))
    }

    override func tearDown() {
        defaults.removePersistentDomain(forName: suite)
    }

    func testHotKeyDefaultsOnCanBeTurnedOffAndRoundTrips() {
        XCTAssertEqual(HotKeyPreference.docket.load(from: defaults)?.string, "ctrl+opt+cmd+t")
        HotKeyPreference.docket.save(nil, to: defaults)
        XCTAssertNil(HotKeyPreference.docket.load(from: defaults))
        HotKeyPreference.docket.save(HotKeyCombo(string: "shift+cmd+space"), to: defaults)
        XCTAssertEqual(defaults.string(forKey: HotKeyPreference.docket.defaultsKey), "shift+cmd+space")
        XCTAssertEqual(HotKeyPreference.docket.load(from: defaults)?.string, "shift+cmd+space")
        defaults.set("shift+t", forKey: HotKeyPreference.docket.defaultsKey)
        XCTAssertEqual(HotKeyPreference.docket.load(from: defaults), HotKeyPreference.docket.default)
    }

    func testActivationPolicyDefaultsToTheDockAndRoundTrips() {
        XCTAssertEqual(DocketActivationPolicy.load(from: defaults), .dockAndMenuBar)
        XCTAssertEqual(DocketActivationPolicy.dockAndMenuBar.appKitPolicy, .regular)
        XCTAssertEqual(DocketActivationPolicy.menuBarOnly.appKitPolicy, .accessory)
        XCTAssertEqual(DocketActivationPolicy.dockOnly.appKitPolicy, .regular)
        XCTAssertEqual(DocketActivationPolicy.allCases.filter { !$0.showsStatusItem }, [.dockOnly])
        defaults.set("nonsense", forKey: DocketActivationPolicy.defaultsKey)
        XCTAssertEqual(DocketActivationPolicy.load(from: defaults), .dockAndMenuBar)
        DocketActivationPolicy.menuBarOnly.save(to: defaults)
        XCTAssertEqual(DocketActivationPolicy.load(from: defaults), .menuBarOnly)
        DocketActivationPolicy.dockOnly.save(to: defaults)
        XCTAssertEqual(defaults.string(forKey: DocketActivationPolicy.defaultsKey), "dock")
        XCTAssertEqual(DocketActivationPolicy.load(from: defaults), .dockOnly)
    }

    func testDefaultFontSizeIsUnsetUntilSavedAndRefusesNonsense() {
        XCTAssertNil(DocketDefaultFontSize.load(from: defaults))
        DocketDefaultFontSize.save(15, to: defaults)
        XCTAssertEqual(DocketDefaultFontSize.load(from: defaults), 15)
        DocketDefaultFontSize.save(500, to: defaults)
        XCTAssertEqual(DocketDefaultFontSize.load(from: defaults), DocketDefaultFontSize.range.upperBound)
        for bad: Any in ["big", 2, 0, -4] {
            defaults.set(bad, forKey: DocketDefaultFontSize.defaultsKey)
            XCTAssertNil(DocketDefaultFontSize.load(from: defaults), "\(bad)")
        }
        DocketDefaultFontSize.save(nil, to: defaults)
        XCTAssertNil(defaults.object(forKey: DocketDefaultFontSize.defaultsKey))
        XCTAssertEqual(DocketDefaultFontSize.label(14), "14 pt")
        XCTAssertEqual(DocketDefaultFontSize.label(13.5), "13.5 pt")
    }

    func testEnvironmentOverridesKeepKnownSingleLineValuesOnly() {
        DocketEnvironmentOverrides.save([
            "DOCKET_DB": "  ~/docket.db  ", "PATH": "a\nb", "HOME": "/elsewhere", "EDITOR": "hx",
        ], to: defaults)
        XCTAssertEqual(DocketEnvironmentOverrides.load(from: defaults), ["DOCKET_DB": "~/docket.db"])
        DocketEnvironmentOverrides.save(["PATH": ""], to: defaults)
        XCTAssertNil(defaults.object(forKey: DocketEnvironmentOverrides.defaultsKey))
        XCTAssertEqual(DocketEnvironmentOverrides.names, ["PATH", "DOCKET_DB"])
    }

    func testOverridesReplaceTheShellsValuesAndKeepTheRest() {
        let shell = LaunchEnvironment(home: "/Users/me", path: "/bin", forwarded: ["DOCKET_DB": "/shell.db"])
        let applied = shell.applying(["PATH": "/opt/bin:/bin", "HOME": "/x", "EDITOR": "hx"])
        XCTAssertEqual(applied.commandEnvironment, [
            "HOME": "/Users/me", "PATH": "/opt/bin:/bin", "DOCKET_DB": "/shell.db", "DOCKET_BELL": "1", "DOCKET_TINT": "1",
        ])
        XCTAssertEqual(applied.value(of: "PATH"), "/opt/bin:/bin")
        XCTAssertEqual(shell.applying(["DOCKET_DB": "/mine.db"]).value(of: "DOCKET_DB"), "/mine.db")
        XCTAssertNil(shell.value(of: "EDITOR"))
    }

    /// Only the database override is forwarded, and nothing is given a value
    /// neither the shell nor Settings set; the bell Docket rings on a row done is
    /// always asked for, since Settings decides what it plays.
    func testTheDatabaseOverrideIsForwardedAndNothingIsDefaulted() {
        XCTAssertEqual(LaunchEnvironment.forwardedNames, ["DOCKET_DB"])
        XCTAssertEqual(LaunchEnvironment(home: "/h", path: "/bin").commandEnvironment,
                       ["HOME": "/h", "PATH": "/bin", "DOCKET_BELL": "1", "DOCKET_TINT": "1"])
        XCTAssertEqual(
            LaunchEnvironment.current(processEnvironment: ["HOME": "/h", "SHELL": "/usr/bin/false", "DOCKET_DB": "/x.db"])
                .commandEnvironment["DOCKET_DB"],
            "/x.db", "an inherited value is forwarded"
        )
    }

    func testTerminalFontDefaultsToBuiltInAndPersists() {
        XCTAssertEqual(DocketTerminalFontPreference.load(from: defaults), .builtIn)
        let model = PreferencesModel(defaults: defaults)
        XCTAssertEqual(model.terminalFont, .builtIn)
        XCTAssertEqual(model.fontChoice, PreferencesModel.builtInFontTag)
        var changes = 0
        model.onTerminalFontChange = { changes += 1 }

        model.fontChoice = PreferencesModel.configFontTag
        XCTAssertNil(model.terminalFont)
        XCTAssertEqual(defaults.string(forKey: DocketTerminalFontPreference.defaultsKey), "ghostty-config")
        XCTAssertNil(PreferencesModel(defaults: defaults).terminalFont)

        model.fontChoice = "Menlo"
        XCTAssertEqual(model.terminalFont, .family("Menlo"))
        XCTAssertEqual(DocketTerminalFontPreference.load(from: defaults), .family("Menlo"))
        XCTAssertTrue(model.fontChoices.contains("Menlo"), "a saved family stays listed")

        model.fontChoice = PreferencesModel.builtInFontTag
        XCTAssertNil(defaults.object(forKey: DocketTerminalFontPreference.defaultsKey), "absence is the built-in")
        XCTAssertEqual(changes, 3)

        defaults.set("Bad\nName", forKey: DocketTerminalFontPreference.defaultsKey)
        XCTAssertEqual(DocketTerminalFontPreference.load(from: defaults), .builtIn)
    }

    func testAnEnvironmentEditAwaitsARelaunchOnlyWhileTheOldValuesRun() {
        let model = PreferencesModel(defaults: defaults)
        var changes = 0
        model.onEnvironmentChange = { changes += 1 }
        model.detectedEnvironment = LaunchEnvironment(home: "/h", path: "/bin", forwarded: ["DOCKET_DB": "/shell.db"])
        XCTAssertFalse(model.environmentAwaitsRelaunch, "no session runs")

        model.sessionEnvironment = model.effectiveEnvironment?.commandEnvironment
        XCTAssertFalse(model.environmentAwaitsRelaunch)

        model.environmentOverrides = ["DOCKET_DB": "/mine.db"]
        XCTAssertTrue(model.environmentAwaitsRelaunch)
        XCTAssertEqual(changes, 1)
        XCTAssertEqual(PreferencesModel(defaults: defaults).environmentOverrides, ["DOCKET_DB": "/mine.db"], "saved")

        model.environmentOverrides = [:]
        XCTAssertFalse(model.environmentAwaitsRelaunch, "back to what runs")
    }

    func testABinaryAwaitsARelaunchOnlyWhenTheNextOneIsAnotherPath() {
        let bundled = DocketBinaryResolver.Resolution(url: URL(fileURLWithPath: "/a/bin/docket"), source: .bundled)
        let same = DocketBinaryResolver.Resolution(url: URL(fileURLWithPath: "/a/bin/../bin/docket"), source: .userDefaultsOverride)
        let other = DocketBinaryResolver.Resolution(url: URL(fileURLWithPath: "/b/docket"), source: .userDefaultsOverride)
        XCTAssertFalse(PreferencesModel.binaryAwaitsRelaunch(running: nil, next: other), "no session runs")
        XCTAssertFalse(PreferencesModel.binaryAwaitsRelaunch(running: bundled, next: nil), "the last Docket keeps running")
        XCTAssertFalse(PreferencesModel.binaryAwaitsRelaunch(running: bundled, next: same), "one path, two spellings")
        XCTAssertTrue(PreferencesModel.binaryAwaitsRelaunch(running: bundled, next: other))

        let model = PreferencesModel(defaults: defaults)
        var next: DocketBinaryResolver.Resolution? = bundled
        model.resolveNextBinary = { _ in next }
        model.binaryOverride = "/b/docket"
        XCTAssertFalse(model.binaryAwaitsRelaunch, "nothing runs yet")

        model.runningBinary = bundled
        model.refreshBinaryStatus()
        XCTAssertFalse(model.binaryAwaitsRelaunch)

        next = other
        model.binaryOverride = "/b/docket "
        XCTAssertTrue(model.binaryAwaitsRelaunch, "the edit is asked about as it is made")

        model.runningBinary = other
        model.refreshBinaryStatus()
        XCTAssertFalse(model.binaryAwaitsRelaunch, "the relaunched Docket is the one named")
    }

    func testALaunchAtLoginFailureIsTheErrorAndWhereToChangeIt() {
        let error = NSError(domain: "t", code: 1, userInfo: [NSLocalizedDescriptionKey: "Operation not permitted."])
        XCTAssertEqual(PreferencesModel.launchAtLoginFailure(error),
                       "Operation not permitted.\nSystem Settings › General › Login Items")
    }

    func testSettingsIsFourTabsInAWindowThatRemembersItsFrame() throws {
        XCTAssertEqual(SettingsTab.allCases.map(\.title), ["General", "Shortcuts", "Terminal", "Advanced"])
        XCTAssertEqual(PreferencesWindowController.frameAutosaveName, "Settings")

        let unsaved = PreferencesWindowController(model: PreferencesModel(defaults: defaults), frameAutosaveName: nil)
        XCTAssertEqual(unsaved.window.title, "Settings")
        XCTAssertEqual(unsaved.window.frameAutosaveName, "")

        let name = "tt-tests-settings-\(UUID().uuidString)"
        defer { UserDefaults.standard.removeObject(forKey: "NSWindow Frame \(name)") }
        let saved = PreferencesWindowController(model: PreferencesModel(defaults: defaults), frameAutosaveName: name)
        XCTAssertEqual(saved.window.frameAutosaveName, name)
        saved.window.setFrameOrigin(NSPoint(x: 123, y: 321))
        saved.window.saveFrame(usingName: name)
        saved.window.setFrameAutosaveName("")

        let reopened = PreferencesWindowController(model: PreferencesModel(defaults: defaults), frameAutosaveName: name)
        XCTAssertEqual(reopened.window.frame.origin, NSPoint(x: 123, y: 321), "opens where it was left, not centered")
        reopened.window.setFrameAutosaveName("")
    }

    func testBinaryStatusComparesTheBundledCopyWithLocalBin() throws {
        let dir = FileManager.default.temporaryDirectory.appendingPathComponent("tt-skew-\(UUID().uuidString)")
        defer { try? FileManager.default.removeItem(at: dir) }
        let bundled = dir.appendingPathComponent("bundled/docket")
        let local = dir.appendingPathComponent("local/docket")
        for url in [bundled, local] {
            try FileManager.default.createDirectory(at: url.deletingLastPathComponent(), withIntermediateDirectories: true)
            try "#!/bin/sh\n".write(to: url, atomically: true, encoding: .utf8)
            try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: url.path)
        }
        let old = "docket version a (commit: a, built: 2026-01-01T00:00:00Z)"
        let new = "docket version b (commit: b, built: 2026-02-01T00:00:00Z)"
        let versions = [bundled.path: new, local.path: old]

        let model = PreferencesModel(defaults: defaults)
        model.bundledBinaryPath = bundled.path
        model.localBinaryPath = local.path
        model.readVersion = { versions[$0].flatMap(DocketVersion.parse) }
        model.refreshBinaryStatus()
        XCTAssertNil(model.runningBinaryNote, "nothing runs yet")

        model.runningBinary = .init(url: bundled, source: .bundled)
        model.runningVersion = DocketVersion.parse(new)
        model.refreshBinaryStatus()
        XCTAssertEqual(model.runningBinaryNote, "Running \(bundled.path): \(new)")
        XCTAssertTrue(model.binarySkewNote?.contains("is older (\(old))") ?? false)

        model.runningVersion = DocketVersion.parse(old)
        model.readVersion = { [bundled.path: old, local.path: new][$0].flatMap(DocketVersion.parse) }
        model.refreshBinaryStatus()
        XCTAssertTrue(model.binarySkewNote?.contains("is newer (\(new))") ?? false)

        model.runningBinary = .init(url: local, source: .localBin)
        model.runningVersion = DocketVersion.parse(new)
        model.refreshBinaryStatus()
        XCTAssertNil(model.binarySkewNote, "only the bundled copy is compared")

        model.runningBinary = .init(url: bundled, source: .bundled)
        model.readVersion = { _ in DocketVersion.parse(new) }
        model.refreshBinaryStatus()
        XCTAssertNil(model.binarySkewNote, "matching copies say nothing")
    }

    func testSamePathReplacementKeepsRunningVersionUntilRelaunch() throws {
        let dir = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: dir) }
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        let path = dir.appendingPathComponent("docket")
        try "old executable".write(to: path, atomically: true, encoding: .utf8)
        let resolution = DocketBinaryResolver.Resolution(url: path, source: .userDefaultsOverride)
        let old = DocketVersion.parse("docket version old")!
        let new = DocketVersion.parse("docket version new")!
        let model = PreferencesModel(defaults: defaults)
        model.runningBinary = resolution
        model.runningVersion = old
        model.runningFingerprint = DocketBinaryFingerprint.read(path.path)
        model.resolveNextBinary = { _ in resolution }
        model.readVersion = { _ in old }
        model.refreshBinaryStatus()
        XCTAssertFalse(model.binaryAwaitsRelaunch)

        try "new executable with the same version label".write(to: path, atomically: true, encoding: .utf8)
        model.refreshBinaryStatus()
        XCTAssertTrue(model.binaryAwaitsRelaunch, "development builds may have identical version strings")
        model.readVersion = { _ in new }
        model.refreshBinaryStatus()
        XCTAssertTrue(model.runningBinaryNote?.hasSuffix(old.line) ?? false)
        XCTAssertTrue(model.nextBinaryNote?.contains(new.line) ?? false)
        model.runningVersion = new
        model.runningFingerprint = DocketBinaryFingerprint.read(path.path)
        model.refreshBinaryStatus()
        XCTAssertFalse(model.binaryAwaitsRelaunch)
        XCTAssertNil(model.nextBinaryNote)
        XCTAssertTrue(model.runningBinaryNote?.hasSuffix(new.line) ?? false)
    }

    func testTheModelStartsFromTheDefaultsAndSavesEachChange() {
        let model = PreferencesModel(defaults: defaults)
        XCTAssertEqual(model.activationPolicy, .dockAndMenuBar)
        XCTAssertEqual(model.hotKey, HotKeyPreference.docket.default)
        XCTAssertEqual(model.binaryOverride, "")
        XCTAssertNil(model.binaryOverrideProblem)
        XCTAssertNil(model.defaultFontSize)

        var policies: [DocketActivationPolicy] = []
        var hotKeys: [HotKeyCombo?] = []
        var fontSizes: [Float?] = []
        model.onActivationPolicyChange = { policies.append($0) }
        model.onHotKeyChange = { hotKeys.append($0) }
        model.onDefaultFontSizeChange = { fontSizes.append($0) }

        model.defaultFontSize = 16
        model.defaultFontSize = 16
        XCTAssertEqual(DocketDefaultFontSize.load(from: defaults), 16)
        XCTAssertEqual(PreferencesModel(defaults: defaults).defaultFontSize, 16, "the next launch starts from it")
        model.defaultFontSize = nil
        XCTAssertEqual(fontSizes, [16, nil])
        XCTAssertNil(defaults.object(forKey: DocketDefaultFontSize.defaultsKey))

        model.activationPolicy = .menuBarOnly
        model.activationPolicy = .menuBarOnly
        model.hotKey = nil
        model.binaryOverride = " /no/such/docket "

        XCTAssertEqual(policies, [.menuBarOnly], "an unchanged value applies nothing")
        XCTAssertEqual(hotKeys, [nil])
        XCTAssertEqual(DocketActivationPolicy.load(from: defaults), .menuBarOnly)
        XCTAssertNil(HotKeyPreference.docket.load(from: defaults))
        XCTAssertEqual(defaults.string(forKey: DocketBinaryResolver.overrideDefaultsKey), "/no/such/docket")
        XCTAssertNotNil(model.binaryOverrideProblem)

        model.binaryOverride = "/bin/sh"
        XCTAssertNil(model.binaryOverrideProblem)
        model.binaryOverride = "  "
        XCTAssertNil(defaults.object(forKey: DocketBinaryResolver.overrideDefaultsKey))
    }

    /// Restore Default shows while a shortcut is another combo or off, and
    /// never while recording.
    func testRestoreDefaultIsOfferedOnlyAwayFromTheDefault() throws {
        for preset in [HotKeyPreference.docket.default, HotKeyPreference.capture.default] {
            XCTAssertFalse(HotKeyRecorderView.offersRestoreDefault(combo: preset, default: preset, recording: false))
            XCTAssertTrue(HotKeyRecorderView.offersRestoreDefault(combo: nil, default: preset, recording: false))
            let other = try XCTUnwrap(HotKeyCombo(string: "ctrl+opt+f5"))
            XCTAssertTrue(HotKeyRecorderView.offersRestoreDefault(combo: other, default: preset, recording: false))
            XCTAssertFalse(HotKeyRecorderView.offersRestoreDefault(combo: other, default: preset, recording: true))
        }
    }

    /// Reload says what it did: applied, applied with Ghostty's diagnostics,
    /// or not applied; reopening Settings clears it.
    func testReloadReportsWhatItFound() {
        XCTAssertEqual(GhosttyConfigReport(applied: true, diagnostics: []).text, "Reloaded.")
        XCTAssertFalse(GhosttyConfigReport(applied: true, diagnostics: []).warning)
        let problems = GhosttyConfigReport(applied: true, diagnostics: ["unknown field: x", "invalid value: y"])
        XCTAssertTrue(problems.warning)
        XCTAssertEqual(problems.text,
                       "Reloaded, with 2 problems in the config:\n• unknown field: x\n• invalid value: y")
        XCTAssertTrue(GhosttyConfigReport(applied: false, diagnostics: []).warning)

        let model = PreferencesModel(defaults: defaults)
        model.ghosttyConfigReport = problems
        model.refresh()
        XCTAssertNil(model.ghosttyConfigReport)
    }

    func testFollowingTheAppearanceDefaultsOnAndSavesEachChange() {
        XCTAssertTrue(DocketFollowAppearancePreference.load(from: defaults))
        let model = PreferencesModel(defaults: defaults)
        XCTAssertTrue(model.followAppearance)

        var changes: [Bool] = []
        model.onFollowAppearanceChange = { changes.append($0) }
        model.followAppearance = false
        model.followAppearance = false
        XCTAssertEqual(changes, [false], "an unchanged value applies nothing")
        XCTAssertFalse(DocketFollowAppearancePreference.load(from: defaults))
        XCTAssertFalse(PreferencesModel(defaults: defaults).followAppearance, "the next launch starts from it")

        model.followAppearance = true
        XCTAssertEqual(changes, [false, true])
        XCTAssertTrue(DocketFollowAppearancePreference.load(from: defaults))
    }

    func testTheDoneSoundDefaultsOffAndSavesEachChange() {
        XCTAssertEqual(DocketDoneSound.load(from: defaults), .none)
        XCTAssertNil(DocketDoneSound.none.sound, "none plays nothing")
        let model = PreferencesModel(defaults: defaults)
        XCTAssertEqual(model.doneSound, .none)

        model.doneSound = .glass
        XCTAssertEqual(DocketDoneSound.load(from: defaults), .glass)
        XCTAssertEqual(PreferencesModel(defaults: defaults).doneSound, .glass, "the next launch starts from it")

        defaults.set("Sosumi?", forKey: DocketDoneSound.defaultsKey)
        XCTAssertEqual(DocketDoneSound.load(from: defaults), .none, "an unknown value reads as off")
        XCTAssertEqual(DocketDoneSound.allCases.map(\.label), ["None", "Glass", "Hero", "Pop", "Purr", "Tink"])
        for choice in DocketDoneSound.allCases where choice != .none {
            XCTAssertNotNil(choice.sound, "macOS has \(choice.rawValue)")
        }
    }

    func testTheOverdueBadgeDefaultsOnAndSavesEachChange() {
        XCTAssertTrue(DocketDockBadgePreference.load(from: defaults))
        let model = PreferencesModel(defaults: defaults)
        XCTAssertTrue(model.dockBadge)

        var changes: [Bool] = []
        model.onDockBadgeChange = { changes.append($0) }
        model.dockBadge = false
        model.dockBadge = false
        XCTAssertEqual(changes, [false], "an unchanged value applies nothing")
        XCTAssertFalse(DocketDockBadgePreference.load(from: defaults))
        XCTAssertFalse(PreferencesModel(defaults: defaults).dockBadge, "the next launch starts from it")
    }

    func testTerminalThemeSelectionPersistsAndNotifiesOnlyOnChanges() throws {
        let model = PreferencesModel(defaults: defaults)
        XCTAssertNil(model.terminalTheme)
        var changes = 0
        model.onTerminalThemeChange = { changes += 1 }

        model.themeName = "Catppuccin Latte"
        model.themeName = "Catppuccin Latte"
        XCTAssertEqual(changes, 1)
        XCTAssertEqual(DocketTerminalThemePreference.load(from: defaults)?.configValue, "Catppuccin Latte")

        model.separateDarkTheme = true
        model.darkThemeName = "Catppuccin Mocha"
        XCTAssertEqual(PreferencesModel(defaults: defaults).terminalTheme?.configValue,
                       "light:Catppuccin Latte,dark:Catppuccin Mocha")
        XCTAssertEqual(changes, 3)

        model.themeName = nil
        XCTAssertNil(defaults.object(forKey: DocketTerminalThemePreference.defaultsKey))
        XCTAssertEqual(changes, 4)
    }

    func testTerminalThemeSyntaxAndThemeDiscovery() throws {
        XCTAssertEqual(TerminalTheme(configValue: "dark:Mocha,light:Latte")?.configValue,
                       "light:Latte,dark:Mocha")
        for bad in ["", "light:Latte", "light:Latte,dark:", "light:Latte,light:Mocha", "A,B", "A\ncommand = /bin/sh"] {
            XCTAssertNil(TerminalTheme(configValue: bad), bad)
        }

        let root = FileManager.default.temporaryDirectory.appendingPathComponent("tt-themes-\(UUID().uuidString)")
        defer { try? FileManager.default.removeItem(at: root) }
        let bundled = root.appendingPathComponent("bundled")
        let user = root.appendingPathComponent("user")
        try FileManager.default.createDirectory(at: bundled, withIntermediateDirectories: true)
        try FileManager.default.createDirectory(at: user, withIntermediateDirectories: true)
        for (directory, names) in [(bundled, ["Latte", "Mocha", ".hidden"]), (user, ["Mocha", "Custom"])] {
            for name in names {
                try "background = #000000\n".write(to: directory.appendingPathComponent(name), atomically: true, encoding: .utf8)
            }
        }
        XCTAssertEqual(TerminalTheme.available(bundled: bundled, user: user), ["Custom", "Latte", "Mocha"])
    }
}

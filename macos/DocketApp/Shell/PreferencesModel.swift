import AppKit
import SwiftUI

/// What Settings › Terminal says under Reload: that the config was applied,
/// with anything Ghostty found wrong in it, or that it was not.
struct GhosttyConfigReport: Equatable {
    let lines: [String]
    let warning: Bool

    init(applied: Bool, diagnostics: [String]) {
        guard applied else {
            lines = ["Could not reload; the terminal keeps its previous config."]
            warning = true
            return
        }
        guard !diagnostics.isEmpty else {
            lines = ["Reloaded."]
            warning = false
            return
        }
        let noun = diagnostics.count == 1 ? "problem" : "problems"
        lines = ["Reloaded, with \(diagnostics.count) \(noun) in the config:"] + diagnostics.map { "• " + $0 }
        warning = true
    }

    var text: String { lines.joined(separator: "\n") }
}

/// Everything Settings edits. Each change is saved to `UserDefaults` as it
/// is made; the app delegate applies the live ones through the callbacks.
final class PreferencesModel: ObservableObject {
    let defaults: UserDefaults

    @Published var activationPolicy: DocketActivationPolicy {
        didSet {
            guard activationPolicy != oldValue else { return }
            activationPolicy.save(to: defaults)
            onActivationPolicyChange?(activationPolicy)
        }
    }

    /// nil is turned off.
    @Published var hotKey: HotKeyCombo? {
        didSet {
            guard hotKey != oldValue else { return }
            DocketHotKeyPreference.save(hotKey, to: defaults)
            onHotKeyChange?(hotKey)
        }
    }

    /// The quick-capture panel's shortcut; nil is turned off.
    @Published var captureHotKey: HotKeyCombo? {
        didSet {
            guard captureHotKey != oldValue else { return }
            DocketCaptureHotKeyPreference.save(captureHotKey, to: defaults)
            onCaptureHotKeyChange?(captureHotKey)
        }
    }

    /// The terminal's colors follow macOS's light or dark appearance.
    @Published var followAppearance: Bool {
        didSet {
            guard followAppearance != oldValue else { return }
            DocketFollowAppearancePreference.save(followAppearance, to: defaults)
            onFollowAppearanceChange?(followAppearance)
        }
    }

    /// The sound a row finished as done plays; `.none`, the default, plays none.
    /// Choosing one plays it, so it is heard before it is kept.
    @Published var doneSound: DocketDoneSound {
        didSet {
            guard doneSound != oldValue else { return }
            doneSound.save(to: defaults)
            doneSound.play()
        }
    }

    /// The Dock icon, or the menu-bar icon without one, carries the overdue count.
    @Published var dockBadge: Bool {
        didSet {
            guard dockBadge != oldValue else { return }
            DocketDockBadgePreference.save(dockBadge, to: defaults)
            onDockBadgeChange?(dockBadge)
        }
    }

    /// Plan the day: its switch and time.
    @Published var noticePlan: DocketNoticePreference {
        didSet {
            guard noticePlan != oldValue else { return }
            noticePlan.save(.plan, to: defaults)
            onNoticeChange?()
        }
    }

    /// Check in: its switch and time.
    @Published var noticeCheckIn: DocketNoticePreference {
        didSet {
            guard noticeCheckIn != oldValue else { return }
            noticeCheckIn.save(.checkIn, to: defaults)
            onNoticeChange?()
        }
    }

    /// What macOS last said about posting notices; refused, the switches say so.
    @Published var noticePermission: DocketNoticePermission = .notAsked

    func notice(_ notice: DocketNotice) -> DocketNoticePreference {
        notice == .plan ? noticePlan : noticeCheckIn
    }

    /// The zoom Docket.app launches at; nil leaves it to the Ghostty config.
    @Published var defaultFontSize: Float? {
        didSet {
            guard defaultFontSize != oldValue else { return }
            DocketDefaultFontSize.save(defaultFontSize, to: defaults)
            onDefaultFontSizeChange?(defaultFontSize)
        }
    }

    /// A selected Ghostty theme, or nil to use the Ghostty config.
    @Published var terminalTheme: TerminalTheme? {
        didSet {
            guard terminalTheme != oldValue else { return }
            DocketTerminalThemePreference.save(terminalTheme, to: defaults)
            onTerminalThemeChange?()
        }
    }

    @Published var availableThemes: [String]

    var themeName: String? {
        get { terminalTheme?.light }
        set { terminalTheme = newValue.flatMap { TerminalTheme($0, dark: terminalTheme?.dark) } }
    }

    var separateDarkTheme: Bool {
        get { terminalTheme?.dark != nil }
        set {
            guard var theme = terminalTheme else { return }
            theme.dark = newValue ? theme.light : nil
            terminalTheme = theme
        }
    }

    var darkThemeName: String {
        get { terminalTheme.map { $0.dark ?? $0.light } ?? "" }
        set {
            guard let light = terminalTheme?.light,
                  let theme = TerminalTheme(light, dark: newValue) else { return }
            terminalTheme = theme
        }
    }

    /// Keep a saved choice visible even if its theme file was removed.
    var themeChoices: [String] {
        var choices = availableThemes
        for name in [terminalTheme?.light, terminalTheme?.dark].compactMap({ $0 }) where !choices.contains(name) {
            choices.append(name)
        }
        return choices
    }

    /// The terminal font: the built-in one by default, an installed family, or
    /// nil to leave the families to the Ghostty config.
    @Published var terminalFont: TerminalFont? {
        didSet {
            guard terminalFont != oldValue else { return }
            DocketTerminalFontPreference.save(terminalFont, to: defaults)
            onTerminalFontChange?()
        }
    }

    /// Installed fixed-pitch families, read when Settings opens.
    @Published var availableFonts: [String] = []

    static let builtInFontTag = "\u{1}built-in"
    static let configFontTag = "\u{1}config"

    /// The font picker's selection: a family name or one of the two tags.
    var fontChoice: String {
        get {
            switch terminalFont {
            case .builtIn: return Self.builtInFontTag
            case .family(let name): return name
            case nil: return Self.configFontTag
            }
        }
        set {
            switch newValue {
            case Self.builtInFontTag: terminalFont = .builtIn
            case Self.configFontTag: terminalFont = nil
            default: terminalFont = TerminalFont.named(newValue) ?? .builtIn
            }
        }
    }

    /// Keep a saved family visible even if it was uninstalled.
    var fontChoices: [String] {
        guard case .family(let name) = terminalFont, !availableFonts.contains(name) else { return availableFonts }
        return availableFonts + [name]
    }

    /// The size the terminal uses while `defaultFontSize` is nil: the Ghostty
    /// config's, set by whoever loads it.
    @Published var configFontSize: Float = 13

    /// Set by whoever registers the shortcut: why it is not working, or what
    /// it collides with.
    @Published var hotKeyProblem: String?
    @Published var captureHotKeyProblem: String?

    @Published var binaryOverride: String {
        didSet {
            let trimmed = binaryOverride.trimmingCharacters(in: .whitespacesAndNewlines)
            if trimmed.isEmpty {
                defaults.removeObject(forKey: DocketBinaryResolver.overrideDefaultsKey)
            } else {
                defaults.set(trimmed, forKey: DocketBinaryResolver.overrideDefaultsKey)
            }
            refreshBinaryRelaunch()
        }
    }

    /// What the login shell reported at launch, set by the app delegate.
    @Published var detectedEnvironment: LaunchEnvironment?

    /// Values typed in Settings in place of the shell's; blank uses the shell's.
    @Published var environmentOverrides: [String: String] {
        didSet {
            guard environmentOverrides != oldValue else { return }
            DocketEnvironmentOverrides.save(environmentOverrides, to: defaults)
            onEnvironmentChange?()
        }
    }

    /// The environment the running Docket started with; nil while none runs.
    @Published var sessionEnvironment: [String: String]?

    /// What the next Docket starts with.
    var effectiveEnvironment: LaunchEnvironment? {
        detectedEnvironment?.applying(environmentOverrides)
    }

    /// The running Docket started with other values than the next one would.
    var environmentAwaitsRelaunch: Bool {
        guard let session = sessionEnvironment, let next = effectiveEnvironment else { return false }
        return next.commandEnvironment != session
    }

    /// The binary this session runs, set by the app delegate once resolved;
    /// its notes are read when Settings opens, not at launch.
    var runningBinary: DocketBinaryResolver.Resolution?
    var runningVersion: DocketVersion?
    var runningFingerprint: DocketBinaryFingerprint?
    /// The Docket the next session would run, resolved the way a session resolves
    /// it; nil when none resolves.
    var resolveNextBinary: (_ searchPath: String) -> DocketBinaryResolver.Resolution?
    /// The next Docket is another binary than the running one.
    @Published private(set) var binaryAwaitsRelaunch = false
    @Published private(set) var nextBinaryNote: String?
    /// Which Docket runs and its version.
    @Published private(set) var runningBinaryNote: String?
    /// A second copy that disagrees with the running one, and what to do.
    @Published private(set) var binarySkewNote: String?
    /// Where the bundled and `~/.local/bin` copies live; the app's own by default.
    var bundledBinaryPath = Bundle.main.resourceURL?.appendingPathComponent("bin/docket").path
    var localBinaryPath = FileManager.default.homeDirectoryForCurrentUser.appendingPathComponent(".local/bin/docket").path
    var readVersion: (String) -> DocketVersion? = { DocketVersion.read(binary: $0) }

    /// What the last Reload in Settings › Terminal found; nil until one.
    @Published var ghosttyConfigReport: GhosttyConfigReport?

    @Published private(set) var launchAtLogin = false
    @Published private(set) var launchAtLoginNote: String?

    var onActivationPolicyChange: ((DocketActivationPolicy) -> Void)?
    var onHotKeyChange: ((HotKeyCombo?) -> Void)?
    var onCaptureHotKeyChange: ((HotKeyCombo?) -> Void)?
    var onDefaultFontSizeChange: ((Float?) -> Void)?
    var onTerminalThemeChange: (() -> Void)?
    var onTerminalFontChange: (() -> Void)?
    var onDockBadgeChange: ((Bool) -> Void)?
    var onNoticeChange: (() -> Void)?
    var onFollowAppearanceChange: ((Bool) -> Void)?
    /// True while the recorder listens, so the live shortcuts can step aside
    /// and be recorded like any other key.
    var onRecordingChange: ((Bool) -> Void)?
    var onOpenGhosttyConfig: (() -> Void)?
    var onReloadGhosttyConfig: (() -> Void)?
    var onEnvironmentChange: (() -> Void)?
    var onRelaunch: (() -> Void)?

    init(defaults: UserDefaults = .standard) {
        self.defaults = defaults
        activationPolicy = .load(from: defaults)
        hotKey = DocketHotKeyPreference.load(from: defaults)
        captureHotKey = DocketCaptureHotKeyPreference.load(from: defaults)
        defaultFontSize = DocketDefaultFontSize.load(from: defaults)
        terminalTheme = DocketTerminalThemePreference.load(from: defaults)
        availableThemes = TerminalTheme.available()
        terminalFont = DocketTerminalFontPreference.load(from: defaults)
        dockBadge = DocketDockBadgePreference.load(from: defaults)
        noticePlan = DocketNoticePreference.load(.plan, from: defaults)
        noticeCheckIn = DocketNoticePreference.load(.checkIn, from: defaults)
        followAppearance = DocketFollowAppearancePreference.load(from: defaults)
        doneSound = DocketDoneSound.load(from: defaults)
        binaryOverride = defaults.string(forKey: DocketBinaryResolver.overrideDefaultsKey) ?? ""
        environmentOverrides = DocketEnvironmentOverrides.load(from: defaults)
        resolveNextBinary = { [defaults] searchPath in
            try? DocketBinaryResolver.live(searchPath: searchPath, defaults: defaults).resolve().get()
        }
    }

    /// Re-reads what may have changed elsewhere, e.g. the login item in System
    /// Settings or a `defaults write`.
    func refresh() {
        terminalTheme = DocketTerminalThemePreference.load(from: defaults)
        availableThemes = TerminalTheme.available()
        terminalFont = DocketTerminalFontPreference.load(from: defaults)
        availableFonts = TerminalFont.installedMonospacedFamilies()
        let stored = defaults.string(forKey: DocketBinaryResolver.overrideDefaultsKey) ?? ""
        if stored != binaryOverride.trimmingCharacters(in: .whitespacesAndNewlines) {
            binaryOverride = stored
        }
        let storedEnvironment = DocketEnvironmentOverrides.load(from: defaults)
        if storedEnvironment != DocketEnvironmentOverrides.sanitized(environmentOverrides) {
            environmentOverrides = storedEnvironment
        }
        refreshLoginItem()
        refreshBinaryStatus()
        ghosttyConfigReport = nil
    }

    /// Reads the running binary's version and, when it is the bundled copy, how
    /// `~/.local/bin/docket` compares.
    func refreshBinaryStatus() {
        refreshBinaryRelaunch()
        guard let running = runningBinary else {
            runningBinaryNote = nil
            binarySkewNote = nil
            return
        }
        let path = running.url.path
        let version = runningVersion
        runningBinaryNote = "Running \(Self.abbreviated(path)): \(version?.line ?? "version unknown")"

        binarySkewNote = nil
        guard running.source == .bundled else { return }
        let other = localBinaryPath
        guard DocketBinaryResolver.isExecutableRegularFile(other),
              let otherVersion = readVersion(other), otherVersion.line != version?.line,
              let built = otherVersion.built, let runningBuilt = version?.built else {
            return
        }
        if built < runningBuilt {
            binarySkewNote = "\(Self.abbreviated(other)) is older (\(otherVersion.line)) "
                + "than the one Docket.app runs: `just install` updates it."
        } else if built > runningBuilt {
            binarySkewNote = "\(Self.abbreviated(other)) is newer (\(otherVersion.line)) "
                + "than the one Docket.app runs: update Docket.app, or choose it below."
        }
    }

    /// Asked as the override changes and as Settings opens, never per
    /// redraw: resolving may read two binaries' versions.
    func refreshBinaryRelaunch() {
        let next = runningBinary == nil ? nil : resolveNextBinary(effectiveEnvironment?.path ?? "")
        let nextVersion = next.flatMap { readVersion($0.url.path) }
        let nextFingerprint = next.flatMap { DocketBinaryFingerprint.read($0.url.path) }
        let versionChanged = runningVersion != nil && nextVersion != nil && runningVersion != nextVersion
        let fileChanged = runningFingerprint != nil && nextFingerprint != nil && runningFingerprint != nextFingerprint
        let awaits = Self.binaryAwaitsRelaunch(running: runningBinary, next: next) || versionChanged || fileChanged
        nextBinaryNote = awaits ? "Available after relaunch: \(nextVersion?.line ?? "updated executable")" : nil
        if awaits != binaryAwaitsRelaunch {
            binaryAwaitsRelaunch = awaits
        }
    }

    /// A running Docket and a resolvable next one at different paths. One that no
    /// longer resolves relaunches nothing: the last Docket keeps running.
    static func binaryAwaitsRelaunch(
        running: DocketBinaryResolver.Resolution?,
        next: DocketBinaryResolver.Resolution?
    ) -> Bool {
        guard let running, let next else { return false }
        return running.url.standardizedFileURL.path != next.url.standardizedFileURL.path
    }

    static func abbreviated(_ path: String) -> String {
        let home = NSHomeDirectory()
        return path.hasPrefix(home + "/") ? "~" + path.dropFirst(home.count) : path
    }

    func refreshLoginItem() {
        launchAtLogin = LoginItem.isEnabled
        launchAtLoginNote = LoginItem.note
    }

    /// Returns the failure, which the note also shows.
    @discardableResult
    func setLaunchAtLogin(_ enabled: Bool) -> String? {
        do {
            try LoginItem.setEnabled(enabled)
            refreshLoginItem()
            return nil
        } catch {
            refreshLoginItem()
            let message = Self.launchAtLoginFailure(error)
            launchAtLoginNote = message
            return message
        }
    }

    /// The error, then where the login item can be changed by hand.
    static func launchAtLoginFailure(_ error: Error) -> String {
        "\(error.localizedDescription)\nSystem Settings › General › Login Items"
    }

    /// Why the override will not work, when it is set; checked the way the
    /// resolver checks it.
    var binaryOverrideProblem: String? {
        let trimmed = binaryOverride.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return nil }
        let path = (trimmed as NSString).expandingTildeInPath
        return DocketBinaryResolver.isExecutableRegularFile(path) ? nil : "Not an executable file."
    }
}

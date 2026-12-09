import AppKit
import SwiftUI

struct PreferencesView: View {
    @ObservedObject var model: PreferencesModel
    @ObservedObject var recorder: HotKeyRecorder
    @ObservedObject var captureRecorder: HotKeyRecorder

    var body: some View {
        TabView {
            ForEach(SettingsTab.allCases, id: \.self) { tab in
                content(tab)
                    .tabItem { Label(tab.title, systemImage: tab.systemImage) }
                    .tag(tab)
            }
        }
    }

    @ViewBuilder
    private func content(_ tab: SettingsTab) -> some View {
        switch tab {
        case .general: general
        case .shortcuts: shortcuts
        case .terminal: terminal
        case .advanced: advanced
        }
    }

    private var general: some View {
        tabForm {
            Section {
                Picker("Show Docket in", selection: $model.activationPolicy) {
                    ForEach(DocketActivationPolicy.allCases, id: \.self) { Text($0.label).tag($0) }
                }
                Toggle("Launch at Login", isOn: Binding(
                    get: { model.launchAtLogin },
                    set: { model.setLaunchAtLogin($0) }
                ))
                if let loginNote = model.launchAtLoginNote {
                    note(loginNote, warning: true)
                }
            }

            Section {
                Toggle("Match macOS appearance", isOn: $model.followAppearance)
                note(model.terminalTheme != nil
                    ? "The theme in Settings › Terminal switches between its light and dark choice with the "
                        + "system. Off, the choice for the appearance at launch stays."
                    : "The terminal turns light or dark with the system, and Docket paints the palette that "
                        + "suits it at once.")
            }

            Section {
                Picker("Sound when a row is done", selection: $model.doneSound) {
                    ForEach(DocketDoneSound.allCases, id: \.self) { Text($0.label).tag($0) }
                }
                note("Plays as a row is closed as done, as its check is drawn. None, the default, plays nothing.")
            }

            Section {
                Toggle(model.activationPolicy.showsDockIcon
                       ? "Show overdue count on the Dock icon"
                       : "Show overdue count beside the menu-bar icon",
                       isOn: $model.dockBadge)
                note("Open rows whose deadline has passed, as docket ls '@overdue' lists them, read once a minute.")
            }

            Section {
                noticeRow(.plan, $model.noticePlan)
                note("When today's new picks have no ready or done task, with what is due, overdue and carried. "
                    + "Otherwise, only what is due or overdue outside Today, if anything.")
                noticeRow(.checkIn, $model.noticeCheckIn)
                note("While Today still holds open picks, as 3 of 5 picks still open.")
                if model.noticePermission == .refused {
                    note("macOS does not let Docket post notices. Allow them in System Settings › Notifications › Docket.",
                         warning: true)
                } else {
                    note("Each at most once a day, at the first minute's read at or after its time; choosing one "
                        + "shows Docket on Today. macOS asks to allow them the first time one has something to say.")
                }
            }
        }
    }

    private var shortcuts: some View {
        tabForm {
            Section {
                LabeledContent("Show and hide Docket") {
                    HotKeyRecorderView(combo: $model.hotKey, defaultCombo: DocketHotKeyPreference.default,
                                       model: model, recorder: recorder, others: [captureRecorder])
                }
                if let problem = model.hotKeyProblem {
                    note(problem, warning: true)
                }
                note("Works from any app. Pressing it while Docket is in front hides Docket. "
                    + "A Karabiner rule can send this same shortcut.")
                LabeledContent("Quick capture") {
                    HotKeyRecorderView(combo: $model.captureHotKey, defaultCombo: DocketCaptureHotKeyPreference.default,
                                       model: model, recorder: captureRecorder, others: [recorder])
                }
                if let problem = model.captureHotKeyProblem {
                    note(problem, warning: true)
                }
                note("Opens a capture field over any app. Enter sends the line to docket add, "
                    + "which reads it as the a key would: #tag, @date, %project, $state, !.")
            }
        }
    }

    private var terminal: some View {
        tabForm {
            Section {
                LabeledContent("Default zoom") {
                    // Reset leads, so the trailing stepper holds still as it appears.
                    HStack {
                        if model.defaultFontSize != nil {
                            Button("Reset") { model.defaultFontSize = nil }
                        }
                        Stepper(
                            DocketDefaultFontSize.label(model.defaultFontSize ?? model.configFontSize),
                            value: Binding(
                                get: { model.defaultFontSize ?? model.configFontSize },
                                set: { model.defaultFontSize = $0.rounded() }
                            ),
                            in: DocketDefaultFontSize.range
                        )
                    }
                }
                note((model.defaultFontSize == nil
                    ? "The Ghostty config's font size. "
                    : "Overrides the Ghostty config's font-size. ")
                    + "⌘+ and ⌘− zoom until Docket.app quits; each launch and ⌘0 return to this size.")

                Picker("Font", selection: $model.fontChoice) {
                    Text("JetBrains Mono Nerd Font (built in)").tag(PreferencesModel.builtInFontTag)
                    Text("From the Ghostty config").tag(PreferencesModel.configFontTag)
                    Divider()
                    ForEach(model.fontChoices, id: \.self) { Text($0).tag($0) }
                }
                note((model.terminalFont == nil
                    ? "Uses the Ghostty config's font-family. "
                    : "Overrides the Ghostty config's font-family. ")
                    + "Any font still draws Docket's icons from Ghostty's built-in Nerd Font symbols.")

                Picker("Theme", selection: $model.themeName) {
                    Text("From the Ghostty config").tag(String?.none)
                    Divider()
                    ForEach(model.themeChoices, id: \.self) { Text($0).tag(String?.some($0)) }
                }
                Toggle("Use another theme in Dark Mode", isOn: $model.separateDarkTheme)
                    .disabled(model.themeName == nil)
                if model.separateDarkTheme {
                    Picker("Dark Mode theme", selection: $model.darkThemeName) {
                        ForEach(model.themeChoices, id: \.self) { Text($0).tag($0) }
                    }
                }
                note((model.themeName == nil
                    ? "Uses the Ghostty config's theme. "
                    : "Overrides the Ghostty config's theme; colors it sets individually still apply. ")
                    + "Changing this recolors the open terminal without changing its zoom.")
            }

            Section {
                LabeledContent("Ghostty config") {
                    HStack {
                        Button("Open") { model.onOpenGhosttyConfig?() }
                        Button("Reload") { model.onReloadGhosttyConfig?() }
                    }
                }
                note(Ghostty.Config.userConfigURL().path
                    .replacingOccurrences(of: NSHomeDirectory(), with: "~"))
                if let report = model.ghosttyConfigReport {
                    note(report.text, warning: report.warning)
                        .textSelection(.enabled)
                }
            }
        }
    }

    private var advanced: some View {
        tabForm {
            Section {
                LabeledContent("Docket binary") {
                    HStack {
                        TextField("", text: $model.binaryOverride, prompt: Text("Automatic"))
                            .labelsHidden()
                            .frame(minWidth: 200)
                        Button("Choose…", action: chooseBinary)
                    }
                }
                if let problem = model.binaryOverrideProblem {
                    note(problem, warning: true)
                }
                if let running = model.runningBinaryNote {
                    note(running)
                }
                if let skew = model.binarySkewNote {
                    note(skew, warning: true)
                }
                if model.binaryAwaitsRelaunch {
                    HStack {
                        note(model.nextBinaryNote ?? "A different Docket is available after relaunch.", warning: true)
                        Spacer()
                        Button("Relaunch Docket") { model.onRelaunch?() }
                    }
                }
                note("Leave empty to use the bundled docket, ~/.local/bin/docket, then PATH; "
                    + "a ~/.local/bin/docket built after the bundled one wins. "
                    + "Takes effect when Docket next starts.")
            }

            Section {
                ForEach(DocketEnvironmentOverrides.names, id: \.self) { name in
                    LabeledContent(name) {
                        let detected = model.detectedEnvironment?.value(of: name)
                        let fallback = LaunchEnvironment.defaultValues[name]
                        TextField("", text: environmentBinding(name), prompt: Text(detected ?? fallback ?? "not set"))
                            .labelsHidden()
                            .font(.system(.body, design: .monospaced))
                            .frame(minWidth: 260)
                            .help(detected.map { "From your login shell: \($0)" }
                                ?? fallback.map { "Your login shell does not set \(name); Docket.app sends \($0)." }
                                ?? "Your login shell does not set \(name).")
                    }
                }
                if model.environmentAwaitsRelaunch {
                    HStack {
                        note("The running Docket started with the previous values.", warning: true)
                        Spacer()
                        Button("Relaunch Docket") { model.onRelaunch?() }
                    }
                }
                note("Gray values are what your login shell sets. Type one to give Docket "
                    + "another; clear it to go back. Docket reads these each time it starts, "
                    + "and quick capture and the overdue count use them too.")
            }
        }
    }

    private func tabForm<Content: View>(@ViewBuilder _ content: () -> Content) -> some View {
        Form(content: content)
            .formStyle(.grouped)
            .frame(width: 520)
            .fixedSize(horizontal: false, vertical: true)
    }

    /// A notice's switch, then its time.
    @ViewBuilder
    private func noticeRow(_ notice: DocketNotice, _ preference: Binding<DocketNoticePreference>) -> some View {
        Toggle(notice.title, isOn: preference.enabled)
        DatePicker(
            "At",
            selection: Binding(
                get: { preference.wrappedValue.time.date(on: Date()) },
                set: { preference.wrappedValue.time = DocketNoticeTime($0) }
            ),
            displayedComponents: .hourAndMinute
        )
        .disabled(!preference.wrappedValue.enabled)
    }

    private func note(_ text: String, warning: Bool = false) -> some View {
        Text(text)
            .font(.callout)
            .foregroundStyle(warning ? Color.orange : Color.secondary)
            .fixedSize(horizontal: false, vertical: true)
    }

    /// One variable's override; an empty field removes it.
    private func environmentBinding(_ name: String) -> Binding<String> {
        Binding(
            get: { model.environmentOverrides[name] ?? "" },
            set: { value in
                var overrides = model.environmentOverrides
                overrides[name] = value.isEmpty ? nil : value
                model.environmentOverrides = overrides
            }
        )
    }

    private func chooseBinary() {
        let panel = NSOpenPanel()
        panel.canChooseFiles = true
        panel.canChooseDirectories = false
        panel.allowsMultipleSelection = false
        panel.treatsFilePackagesAsDirectories = true
        panel.message = "Choose the Docket binary Docket.app runs."
        if panel.runModal() == .OK, let url = panel.url {
            model.binaryOverride = url.path
        }
    }
}

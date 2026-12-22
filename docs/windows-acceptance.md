# Windows Winc release acceptance / Windows 真机验收

Run this on a disposable, local Windows Winc profile, not a production application.
Record Winc version, Windows edition/architecture, JDK, plugin version, commit, exact
ZIP name and SHA-256. The published Windows launcher is native; Go is not required.
A GitHub Actions check, Linux Winc validator or cross-compile is not a GUI pass.

1. Verify the ZIP against SHA256SUMS. Extract it into a path containing a space.
   Do not add its dist folder to PATH. Load that directory as a development plugin,
   enable it, approve the scoped launcher permissions, and open the demo project.
   Confirm no five-button warning. If trying it alongside a different script-plugin
   ID, disable only the duplicate Spring Boot plugin in this test profile.
2. Use a disposable multi-module project with apps A and B on different HTTP ports
   and a shared library; identify each app by a distinct response. Choose B in
   Configure (not the default); launch there and confirm B answers.
3. From the same Configure entry start A too. Remove A from the fixture configuration.
   Stop only its running instance from the Stop picker. Verify A's port is reusable
   and B still answers. Restore the fixture configuration.
4. Start Debug from Configure with a free loopback JDWP port. Attach a Java debugger,
   verify a saved breakpoint and detach; then stop the app. This checks the plugin
   launch, not a native Winc Java debugger.
5. Change a shared module's saved source and use the plugin's DevTools compile action
   in a DevTools-enabled fixture. Confirm the running app serves the changed value.
   Reopen Configure and verify a one-time JVM property from B is absent in A.
6. Record pass/fail and observed app/port/property per step; record what was not
   exercised. Restore the disposable profile. Only tag an approved tested commit.

Automation runs packaged discovery without PATH, plus real Maven/JVM integration on
native CI. Windows/Linux ARM64 packages are cross-built until separately tested there.

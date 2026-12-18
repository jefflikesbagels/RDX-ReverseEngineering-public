package app

import (
	"context"

	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/toolchain"
)

// The requested scope is captured in the single-use ticket. A confirmation
// cannot expand an ADB-only request to include scripts or development tools.
func (e *Engine) prepare(r Result, action, root string) (Result, error) {
	description := "missing PowerShell 7, JDK 17, Android SDK and ADB tools"
	switch action {
	case "setup-adb":
		description = "only Android Platform-Tools (ADB)"
	case "setup-check":
		description = "missing PowerShell 7 and Android Platform-Tools (ADB)"
	case "setup-powershell":
		description = "only portable PowerShell 7"
	}
	question := "Download " + description + " for this user?"
	if action != "setup-powershell" {
		question += " Android setup accepts the SDK license. Review https://developer.android.com/studio#terms and continue only if you agree."
	}
	return e.ask(r, question, func(ctx context.Context, log func(string)) (Result, error) {
		var err error
		switch action {
		case "setup":
			err = toolchain.Setup(ctx, root, log)
		case "setup-adb", "setup-check":
			err = toolchain.SetupADB(ctx, root, log)
		}
		if err == nil && action != "setup-adb" {
			err = toolchain.SetupPowerShell(ctx, log)
		}
		tools := toolchain.Discover(root)
		if err != nil {
			return Result{Tools: &tools}, err
		}
		ready := "Toolchain ready."
		switch action {
		case "setup-adb":
			ready = "ADB is ready for USB connections."
		case "setup-check":
			ready = "USB and T400 compatibility tools are ready."
		case "setup-powershell":
			ready = "PowerShell 7 is ready."
		}
		return Result{Summary: ready, Tools: &tools}, nil
	})
}

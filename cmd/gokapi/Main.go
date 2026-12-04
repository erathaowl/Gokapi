//go:build go1.25

package main

/**
Main routine
*/

import (
	"fmt"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"

	"github.com/forceu/gokapi/internal/configuration/database/migration"
	"github.com/forceu/gokapi/internal/helper/systemd"
	"github.com/forceu/gokapi/internal/logging/serverstats"

	"github.com/forceu/gokapi/internal/configuration"
	"github.com/forceu/gokapi/internal/configuration/cloudconfig"
	"github.com/forceu/gokapi/internal/configuration/database"
	"github.com/forceu/gokapi/internal/configuration/setup"
	"github.com/forceu/gokapi/internal/encryption"
	"github.com/forceu/gokapi/internal/environment"
	"github.com/forceu/gokapi/internal/environment/flagparser"
	"github.com/forceu/gokapi/internal/logging"
	"github.com/forceu/gokapi/internal/storage"
	"github.com/forceu/gokapi/internal/storage/filesystem"
	"github.com/forceu/gokapi/internal/storage/filesystem/s3filesystem/aws"
	"github.com/forceu/gokapi/internal/webserver"
	"github.com/forceu/gokapi/internal/webserver/authentication"
	"github.com/forceu/gokapi/internal/webserver/authentication/totp"
	"github.com/forceu/gokapi/internal/webserver/authentication/passkey"
	"github.com/forceu/gokapi/internal/webserver/ssl"
)

// versionGokapi is the current version in readable form.
const versionGokapi = "2.2.5-dev"

// The following calls update the version numbers, update documentation, minify Js/CSS and build the WASM modules
//go:generate go run "../../build/go-generate/updateVersionNumbers.go"
//go:generate go run "../../build/go-generate/updateProtectedUrls.go"
//go:generate go run "../../build/go-generate/updateEnvVariables.go"
//go:generate go run "../../build/go-generate/updateApiRouting.go"
//go:generate go run "../../build/go-generate/buildWasm.go"
//go:generate go run "../../build/go-generate/copyStaticFiles.go"
//go:generate go run "../../build/go-generate/minifyStaticContent.go"

// Main routine that is called on startup
func main() {
	passedFlags := flagparser.ParseFlags()
	handleServiceInstall(passedFlags)
	handleDbMigration(passedFlags)

	showVersion(passedFlags)
	if passedFlags.ResetPasskeys != "" {
		resetPasskeysOffline(passedFlags.ResetPasskeys)
		return
	}
	if passedFlags.ResetTotp != "" {
		resetTotpOffline(passedFlags.ResetTotp)
		return
	}
	fmt.Println(logo)
	fmt.Println("Gokapi v" + versionGokapi + " starting")
	setup.RunIfFirstStart()
	configuration.Load()
	if !reconfigureServer(passedFlags) {
		configuration.ConnectDatabase()
	}

	setDeploymentPassword(passedFlags)
	checkIfUserExists()
	if err := totp.CheckKey(); err != nil {
		fmt.Println("TOTP startup check failed:", err)
		osExit(1)
		return
	}
	if err := passkey.ReconcileOrigin(); err != nil {
		fmt.Println("Passkey startup check failed:", err)
		osExit(1)
		return
	}
	encryption.Init(*configuration.Get())
	authentication.Init(configuration.Get().Authentication)
	createSsl(passedFlags)
	initCloudConfig(passedFlags)
	storage.CleanUp(true)
	logging.LogStartup()
	showDeprecationWarnings()
	serverstats.Init()
	go webserver.Start()

	c := make(chan os.Signal)
	signal.Notify(c, os.Interrupt, syscall.SIGTERM)
	<-c
	shutdown()
	os.Exit(0)
}

// resetTotpOffline is an operator-only recovery command. Stop the serving
// instance before running it against the same persistent configuration/database.
func resetTotpOffline(username string) {
	env := environment.New()
	if _, err := os.Stat(env.ConfigPath); err != nil {
		fmt.Println("Cannot load existing configuration:", err)
		osExit(1)
		return
	}
	configuration.Load()
	configuration.ConnectDatabase()
	defer database.Close()
	user, ok := database.GetUserByName(username)
	if !ok {
		fmt.Println("Unknown account")
		osExit(1)
		return
	}
	if _, err := totp.Reset(user.Id); err != nil {
		fmt.Println("TOTP reset failed:", err)
		osExit(1)
		return
	}
	totp.RevokeAccess(user.Id)
	logging.LogTotpChange("reset by local operator", user, user)
	fmt.Println("TOTP reset completed for", user.Name)
}

func resetPasskeysOffline(username string) {
	env := environment.New()
	if _, err := os.Stat(env.ConfigPath); err != nil {
		fmt.Println("Cannot load existing configuration:", err)
		osExit(1)
		return
	}
	configuration.Load()
	configuration.ConnectDatabase()
	defer database.Close()
	user, ok := database.GetUserByName(username)
	if !ok {
		fmt.Println("Unknown account")
		osExit(1)
		return
	}
	if _, err := passkey.Reset(user.Id); err != nil {
		fmt.Println("Passkey reset failed:", err)
		osExit(1)
		return
	}
	logging.LogPasskeyChange("reset by local operator", user, user)
	fmt.Println("TOTP reset completed for", user.Name)
}

func shutdown() {
	fmt.Println("Shutting down...")
	webserver.Shutdown()
	serverstats.Shutdown()
	logging.LogShutdown()
	database.Close()
}

// Checks for command line arguments that have to be parsed before loading the configuration
func showVersion(passedFlags flagparser.MainFlags) {
	if !passedFlags.ShowVersion {
		return
	}
	fmt.Println("Gokapi v" + versionGokapi)
	fmt.Println()
	fmt.Println("Builder: " + environment.Builder)
	fmt.Println("Build Date: " + environment.BuildTime)
	fmt.Println("Is Docker Version: " + environment.IsDocker)
	info, ok := debug.ReadBuildInfo()
	if ok {
		fmt.Println("Go Version: " + info.GoVersion)
	} else {
		fmt.Println("Go Version: unknown")
	}
	if info == nil {
		fmt.Println("Build Settings: unknown")
	} else {
		parseBuildSettings(info.Settings)
	}
	osExit(0)
}

func showDeprecationWarnings() {
	for _, dep := range configuration.GetEnvironment().ActiveDeprecations {
		fmt.Println()
		fmt.Println("WARNING, deprecated feature: " + dep.Name)
		fmt.Println(dep.Description)
		fmt.Println("See " + dep.DocUrl + " for more information.")
		fmt.Println()
		logging.LogDeprecation(dep)
	}
}

func parseBuildSettings(infos []debug.BuildSetting) {
	lookups := make(map[string]string)
	lookups["-tags"] = "Build Tags"
	lookups["vcs.revision"] = "Git Commit"
	lookups["vcs.time"] = "Git Commit Timestamp"
	lookups["GOARCH"] = "Architecture"
	lookups["GOOS"] = "Operating System"

	for key, value := range lookups {
		result := "None"
		for _, buildSetting := range infos {
			if buildSetting.Key == key {
				result = buildSetting.Value
				break
			}
		}
		fmt.Println(value + ": " + result)
	}

	for _, info := range infos {
		if info.Key == "vcs.modified" {
			if info.Value == "true" {
				fmt.Println("Code has been modified after last git commit")
			}
			break
		}
	}
}

func initCloudConfig(passedFlags flagparser.MainFlags) {
	cConfig, ok := cloudconfig.Load()
	if ok && aws.Init(cConfig.Aws) {
		fmt.Println("Saving new files to cloud storage")
		filesystem.SetAws()
		encLevel := configuration.Get().Encryption.Level
		env := environment.New()
		corsCheckDisabled := passedFlags.DisableCorsCheck || env.DisableCorsCheck
		if !corsCheckDisabled && (encLevel == encryption.FullEncryptionStored || encLevel == encryption.FullEncryptionInput || encLevel == encryption.EndToEndEncryption) {
			ok, err := aws.IsCorsCorrectlySet(cConfig.Aws.Bucket, configuration.Get().ServerUrl)
			if err != nil {
				fmt.Println("Warning: Cannot check CORS settings. " + err.Error())
				fmt.Println("If your provider does not implement the CORS API call and you are certain that it is set correctly, you can disable this check with --disable-cors-check")
			} else {
				if !ok {
					fmt.Println("Warning: CORS settings for bucket " + cConfig.Aws.Bucket + " might not be set correctly. Download might not be possible with encryption.")
				}
			}
		}
	} else {
		fmt.Println("Saving new files to local storage")
	}
}

// Checks for command line arguments that have to be parsed after loading the configuration
func reconfigureServer(passedFlags flagparser.MainFlags) bool {
	if passedFlags.Reconfigure {
		logging.LogSetup()
		setup.RunConfigModification()
		return true
	}
	return false
}

func createSsl(passedFlags flagparser.MainFlags) {
	if passedFlags.CreateSsl {
		ssl.GenerateIfInvalidCert(configuration.Get().ServerUrl, true)
	}
}

func checkIfUserExists() {
	if len(database.GetAllUsers()) == 0 {
		fmt.Println("No user found in database. Please run setup first or create user with --deployment-password")
		os.Exit(1)
	}
}

func handleDbMigration(passedFlags flagparser.MainFlags) {
	if !passedFlags.Migration.DoMigration {
		return
	}
	migration.Do(passedFlags.Migration)
	osExit(0)
}

func handleServiceInstall(passedFlags flagparser.MainFlags) {
	if passedFlags.InstallService && passedFlags.UninstallService {
		fmt.Println("Error: Both install and uninstall flags are set.")
		osExit(1)
	}
	if passedFlags.InstallService {
		systemd.InstallService()
		osExit(0)
	}
	if passedFlags.UninstallService {
		systemd.UninstallService()
		osExit(0)
	}
}

func setDeploymentPassword(passedFlags flagparser.MainFlags) {
	if passedFlags.DeploymentPassword == "" {
		return
	}
	logging.LogDeploymentPassword()
	configuration.SetDeploymentPassword(passedFlags.DeploymentPassword)
}

var osExit = os.Exit

// ASCII art logo
const logo = `
██████   ██████   ██   ██  █████  ██████  ██ 
██       ██    ██ ██  ██  ██   ██ ██   ██ ██ 
██   ███ ██    ██ █████   ███████ ██████  ██ 
██    ██ ██    ██ ██  ██  ██   ██ ██      ██ 
 ██████   ██████  ██   ██ ██   ██ ██      ██ 
                                             `

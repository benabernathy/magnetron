package main

import (
	_ "embed"
	"fmt"
	"log"
	"magnetron/internal/api"
	"magnetron/internal/config"
	"magnetron/internal/registry"
	"os"
	"runtime/debug"

	"gopkg.in/yaml.v3"

	cli "github.com/urfave/cli/v2"
)

var magnetronVersion = "0.6.0"

const (
	configFileEnv   = "MAGNETRON_CONFIG_FILE"
	passwordFileEnv = "MAGNETRON_PASSWORD_FILE"
)

var (
	//go:embed banner.txt
	banner string
)

var Commit = func() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, setting := range info.Settings {
			if setting.Key == "vcs.revision" {
				return setting.Value
			}
		}
	} else {
		fmt.Println("oops")
	}

	return ""
}()

func main() {

	app := &cli.App{
		Commands: []*cli.Command{
			{
				Name:    "config",
				Aliases: []string{"c"},
				Usage:   "options for configuration",
				Subcommands: []*cli.Command{
					{
						Name:   "init",
						Usage:  "initializes a default configuration",
						Action: initConfig,
					},
					{
						Name:   "validate",
						Usage:  "validates a configuration file",
						Action: validateConfig,
					},
					{
						Name:   "show",
						Usage:  "shows an effective configuration",
						Action: showEffectiveConfig,
					},
				},
			},
			{
				Name:    "password",
				Aliases: []string{"p"},
				Usage:   "options for password management",
				Subcommands: []*cli.Command{
					{
						Name:   "init",
						Usage:  "initializes a default password configuration",
						Action: initPasswordConfig,
					},
					{
						Name:   "validate",
						Usage:  "validates a password configuration file",
						Action: validatePasswordConfig,
					},
					{
						Name:   "encrypt",
						Usage:  "encrypts a password",
						Action: encryptPassword,
					},
					{
						Name:   "check",
						Usage:  "checks a password against the supplied password file",
						Action: checkPassword,
					},
				},
			},
			{
				Name:    "serve",
				Aliases: []string{"s"},
				Usage:   "runs the listen server",
				Action:  serve,
			},
			{
				Name:    "version",
				Aliases: []string{"v"},
				Usage:   "prints the version",
				Action:  version,
			},
		},
	}

	if err := app.Run(os.Args); err != nil {
		log.Fatal(err)
	}

}

// filePath accepts an explicit positional path first, falling back to an
// environment variable only when no positional argument is supplied.
func filePath(cCtx *cli.Context, envName, description string) (string, error) {
	switch cCtx.Args().Len() {
	case 0:
		if path := os.Getenv(envName); path != "" {
			return path, nil
		}
	case 1:
		if path := cCtx.Args().First(); path != "" {
			return path, nil
		}
	}
	return "", fmt.Errorf("expected one %s path or set %s without a path argument", description, envName)
}

func readEffectiveConfig(path string) config.Config {
	cfg := config.ReadConfigFile(path)
	if passwordPath := os.Getenv(passwordFileEnv); passwordPath != "" {
		cfg.PasswordFile = passwordPath
	}
	return cfg
}

func initConfig(cCtx *cli.Context) error {

	configDest, err := filePath(cCtx, configFileEnv, "configuration destination file")
	if err != nil {
		return err
	}
	defaultConfig := config.GetDefaultConfig()
	config.WriteConfig(defaultConfig, configDest)

	fmt.Println("Generated default configuration and saved at:", configDest)

	return nil
}

func validateConfig(cCtx *cli.Context) error {

	configPath, err := filePath(cCtx, configFileEnv, "configuration file")
	if err != nil {
		return err
	}

	c := readEffectiveConfig(configPath)

	c.Validate()

	log.Println("Validated configuration.")
	return nil
}

func showEffectiveConfig(cCtx *cli.Context) error {
	log.Println("Effective configuration is...")

	configPath, err := filePath(cCtx, configFileEnv, "configuration file")
	if err != nil {
		return err
	}

	cfg := readEffectiveConfig(configPath)

	configYaml, err := yaml.Marshal(&cfg)

	if err != nil {
		log.Fatal("Could not marshal config data.", err)
	}

	log.Println("\n\n", string(configYaml))

	return nil
}

func serve(cCtx *cli.Context) error {

	fmt.Println(banner)

	log.Printf("Magnetron Hotline Tracker %s, %s", magnetronVersion, Commit)

	configPath, err := filePath(cCtx, configFileEnv, "configuration file")
	if err != nil {
		return err
	}
	cfg := readEffectiveConfig(configPath)

	var passwordCfg *config.PasswordConfig
	if cfg.EnablePasswords {
		passwordCfg = config.ReadPasswordConfigFile(cfg.PasswordFile)
	}

	if err := api.NewRestService(&cfg); err != nil {
		return err
	} else {

		go func() { api.RestServiceInstance.Serve() }()
	}

	if err := registry.NewRegistry(&cfg, passwordCfg); err != nil {
		return err
	} else {
		registry.RegistryInstance.Serve()
	}

	return nil
}

func version(cCtx *cli.Context) error {
	fmt.Println("Version:", magnetronVersion)
	fmt.Println("Commit:", Commit)
	return nil
}

func encryptPassword(cCtx *cli.Context) error {

	password, err := registry.PromptUserForPassword()

	if err != nil {
		fmt.Println("Error while prompting for password:", err)
	}

	hashedPassword, err := registry.EncryptPassword(password)

	if err != nil {
		fmt.Println("Error while encrypting password:", err)
	}

	fmt.Println("\n\n" + hashedPassword)

	return nil
}

func checkPassword(cCtx *cli.Context) error {

	passwordPath, err := filePath(cCtx, passwordFileEnv, "password configuration file")
	if err != nil {
		return err
	}

	passwordConfig := config.ReadPasswordConfigFile(passwordPath)

	password, err := registry.PromptUserForPassword()

	if err != nil {
		fmt.Println("Error while prompting for password:", err)
	}

	if registry.CheckPassword(password, *passwordConfig) {
		fmt.Println("\nPassword is valid.")
	} else {
		fmt.Println("\nPassword is invalid.")
	}

	return nil
}

func initPasswordConfig(cCtx *cli.Context) error {

	configDest, err := filePath(cCtx, passwordFileEnv, "password configuration destination file")
	if err != nil {
		return err
	}
	defaultConfig := config.GetDefaultPasswordConfig()
	config.WritePasswordConfig(*defaultConfig, configDest)

	fmt.Println("Generated default password configuration and saved at:", configDest)

	return nil
}

func validatePasswordConfig(cCtx *cli.Context) error {

	configPath, err := filePath(cCtx, passwordFileEnv, "password configuration file")
	if err != nil {
		return err
	}

	c := config.ReadPasswordConfigFile(configPath)

	c.Validate()

	log.Println("Validated password configuration.")
	return nil
}

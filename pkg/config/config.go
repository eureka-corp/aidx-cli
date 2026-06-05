package config

import (
	"os"
	"path"
	"strings"

	"github.com/spf13/viper"
)

const appName = "aidx"

func GetDir() string {
	if os.Getenv("XDG_CONFIG_HOME") != "" {
		return path.Join(os.Getenv("XDG_CONFIG_HOME"), appName)
	}
	return path.Join(os.Getenv("HOME"), "."+appName)
}

func Setup() error {
	viper.SetEnvPrefix("AIDX")
	viper.SetEnvKeyReplacer(strings.NewReplacer("-", "_"))
	viper.SetConfigType("yaml")
	viper.SetConfigName("config")
	viper.AddConfigPath(GetDir())
	viper.AutomaticEnv()

	if _, err := os.Stat(GetDir()); os.IsNotExist(err) {
		if err := os.MkdirAll(GetDir(), 0o750); err != nil {
			return err
		}
	}

	if err := viper.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return err
		}
	}

	return nil
}

func Save() error {
	configPath := path.Join(GetDir(), "config.yaml")
	return viper.WriteConfigAs(configPath)
}

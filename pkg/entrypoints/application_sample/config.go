package application_sample

import (
	"github.com/chigopher/pathlib"
	"go.yaml.in/yaml/v4"
)

// UnmarshalConfig wraps the yaml.Unmarshaling process for entrypoint configuration files.
// This includes ensuring that the necessary providers from other parts of the application
// are loaded.
func UnmarshalConfig(path *pathlib.Path, config *EntrypointConfig) error {
	data, err := path.ReadFile()
	if err != nil {
		return err
	}
	return yaml.Load(data, config, YamlOption())
}

// YamlOption returns the correct YAML options for decoding entrypoint configuration.
func YamlOption() yaml.Option {
	return yaml.Options()
}

// EntrypointConfig unmarshals to configure the application.
type EntrypointConfig struct {
}

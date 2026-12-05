package cmd

import (
	"reflect"
	"testing"

	"github.com/soerenschneider/barnacle/internal/config"
)

func TestServeConfigFlagsTakePrecedence(t *testing.T) {
	fromFile := config.ServeConfig{
		Listen: "0.0.0.0:9000", BasePath: "/file", AllowedHosts: []string{"file.example.com"}, ReadOnly: true,
	}

	// flags that are not given keep the values of the config file
	if got := serveConfig(serveCmd, fromFile); !reflect.DeepEqual(got, fromFile) {
		t.Errorf("without flags: got %+v, want %+v", got, fromFile)
	}

	if err := serveCmd.ParseFlags([]string{"--listen", "127.0.0.1:1234", "--read-only=false", "--allowed-host", "a", "--allowed-host", "b"}); err != nil {
		t.Fatal(err)
	}
	want := config.ServeConfig{Listen: "127.0.0.1:1234", BasePath: "/file", AllowedHosts: []string{"a", "b"}, ReadOnly: false}
	if got := serveConfig(serveCmd, fromFile); !reflect.DeepEqual(got, want) {
		t.Errorf("with flags: got %+v, want %+v", got, want)
	}
}

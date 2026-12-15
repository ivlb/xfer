package workflows

import (
	"embed"
	"fmt"
)

//go:embed common.sh upload.sh download.sh hub.sh
var Scripts embed.FS

func Script(name string) ([]byte, error) {
	common, err := Scripts.ReadFile("common.sh")
	if err != nil {
		return nil, err
	}
	var entry string
	switch name {
	case "upload":
		entry = "\nmain \"$@\"\n"
	case "prepare-image":
		name, entry = "upload", "\nprepare_relay_image \"$@\"\n"
	case "hub":
		entry = "\nmain \"$@\"\n"
	case "push-loaded":
		name, entry = "hub", "\nhub_login\nhub_loaded_image_to_hub \"$1\"\n"
	case "load-image":
		name, entry = "upload", "\nneed_cmd docker\nneed_cmd zstd\nzstd -dc -- \"$1\" | docker load\n"
	}
	body, err := Scripts.ReadFile(fmt.Sprintf("%s.sh", name))
	if err != nil {
		return nil, err
	}
	return append(append(common, body...), entry...), nil
}

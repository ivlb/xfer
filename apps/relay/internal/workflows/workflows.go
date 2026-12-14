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
	}
	body, err := Scripts.ReadFile(fmt.Sprintf("%s.sh", name))
	if err != nil {
		return nil, err
	}
	return append(append(common, body...), entry...), nil
}

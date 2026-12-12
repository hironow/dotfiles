//go:build windows

package fixture

// ruleid: agentcore-go-json-import
import "encoding/json"

// ruleid: agentcore-go-json-import
import (
	"fmt"
	jsonv2 "encoding/json/v2"
)

// ruleid: agentcore-go-json-import
import _ "encoding/json/jsontext"

// ruleid: agentcore-go-json-import
import . "encoding/json"

// ok: agentcore-go-json-import
import (
	json "github.com/goccy/go-json"
	"example.org/encoding/json"
)

// ok: agentcore-go-json-import
const doc = `import "encoding/json"`

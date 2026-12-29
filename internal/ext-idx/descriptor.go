// File: "descriptor.go"

package idxlua

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"sort"
	"strings"
	"time"

	lua "github.com/yuin/gopher-lua"
)

const (
	descriptorTimeout = 2 * time.Second
	declaredKinds     = " func var source method import class arrow interface type enum module struct trait prototype macro typedef namespace property object typealias "
)

var (
	errDescriptor = errors.New("idxlua: invalid analyzer descriptor")

	analyzerIDPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)
	extensionPattern  = regexp.MustCompile(`^[a-z0-9]{1,16}$`)
	analyzerFile      = regexp.MustCompile(`^idx-([a-z][a-z0-9-]{0,63})\.lua$`)
)

// languageSpec describes one language declared by an analyzer descriptor.
type languageSpec struct {
	extensions []string
	kinds      []string
	kindSet    string
}

// descriptor is the validated metadata returned by an analyzer file.
type descriptor struct {
	id          string
	version     int
	languages   map[string]languageSpec
	extensions  map[string]string
	fingerprint string
}

// inspectDescriptor executes the analyzer chunk in an isolated VM and validates
// the version 1 descriptor it returns.
func inspectDescriptor(proto *lua.FunctionProto, fileName, fingerprint string) (*descriptor, error) {
	fileID, err := analyzerFileID(fileName)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), descriptorTimeout)
	defer cancel()
	vm := newAnalyzerVM(ctx)
	defer vm.Close()
	if err := vm.CallByParam(lua.P{Fn: vm.NewFunctionFromProto(proto), NRet: 1, Protect: true}); err != nil {
		return nil, errDescriptor
	}
	table, ok := vm.Get(-1).(*lua.LTable)
	if !ok {
		return nil, errDescriptor
	}
	contract, ok := table.RawGetString("contract").(lua.LNumber)
	if !ok || float64(contract) != 1 {
		return nil, errDescriptor
	}
	id, ok := table.RawGetString("id").(lua.LString)
	if !ok || string(id) != fileID || !analyzerIDPattern.MatchString(string(id)) {
		return nil, errDescriptor
	}
	versionValue, ok := table.RawGetString("version").(lua.LNumber)
	version := int(versionValue)
	if !ok || version < 1 || float64(version) != float64(versionValue) || version > 1<<30 {
		return nil, errDescriptor
	}
	languagesTable, ok := table.RawGetString("languages").(*lua.LTable)
	if !ok {
		return nil, errDescriptor
	}
	if _, ok := table.RawGetString("analyze").(*lua.LFunction); !ok {
		return nil, errDescriptor
	}
	languages := make(map[string]languageSpec)
	extensions := make(map[string]string)
	var languageNames []string
	languagesTable.ForEach(func(key, value lua.LValue) {
		name, nameOK := key.(lua.LString)
		specTable, specOK := value.(*lua.LTable)
		if !nameOK || !specOK || !analyzerIDPattern.MatchString(string(name)) {
			err = errDescriptor
			return
		}
		language := string(name)
		if _, exists := languages[language]; exists {
			err = errDescriptor
			return
		}
		exts, extensionsOK := stringArray(specTable.RawGetString("extensions"))
		kinds, kindsOK := stringArray(specTable.RawGetString("kinds"))
		if !extensionsOK || !kindsOK || len(exts) == 0 || len(kinds) == 0 {
			err = errDescriptor
			return
		}
		seenExt := make(map[string]bool, len(exts))
		for _, ext := range exts {
			if !extensionPattern.MatchString(ext) || reservedExtension(ext) || seenExt[ext] {
				err = errDescriptor
				return
			}
			if _, used := extensions[ext]; used {
				err = errDescriptor
				return
			}
			seenExt[ext] = true
			extensions[ext] = language
		}
		seenKind := make(map[string]bool, len(kinds))
		for _, kind := range kinds {
			if !strings.Contains(declaredKinds, " "+kind+" ") || seenKind[kind] {
				err = errDescriptor
				return
			}
			seenKind[kind] = true
		}
		languageNames = append(languageNames, language)
		spec := languageSpec{extensions: exts, kinds: kinds, kindSet: " " + strings.Join(kinds, " ") + " "}
		languages[language] = spec
	})
	if err != nil || len(languages) == 0 {
		return nil, errDescriptor
	}
	sort.Strings(languageNames)
	return &descriptor{id: string(id), version: version, languages: languages, extensions: extensions, fingerprint: fingerprint}, nil
}

func analyzerFileID(fileName string) (string, error) {
	base := fileName
	if i := strings.LastIndexByte(base, '/'); i >= 0 {
		base = base[i+1:]
	}
	m := analyzerFile.FindStringSubmatch(base)
	if m == nil {
		return "", errDescriptor
	}
	return m[1], nil
}

func stringArray(value lua.LValue) ([]string, bool) {
	table, ok := value.(*lua.LTable)
	if !ok {
		return nil, false
	}
	count := table.Len()
	out := make([]string, 0, count)
	valid := true
	for i := 1; i <= count; i++ {
		text, ok := table.RawGetInt(i).(lua.LString)
		if !ok {
			return nil, false
		}
		out = append(out, string(text))
	}
	seen := 0
	table.ForEach(func(key, _ lua.LValue) {
		seen++
		number, ok := key.(lua.LNumber)
		if !ok || float64(number) < 1 || float64(number) > float64(count) || float64(int(number)) != float64(number) {
			valid = false
		}
	})
	if !valid || seen != count {
		return nil, false
	}
	return out, true
}

func reservedExtension(ext string) bool {
	switch ext {
	case "go", "md", "txt", "1", "5", "8":
		return true
	}
	return false
}

func sourceFingerprint(source string) string {
	sum := sha256.Sum256([]byte(source))
	return hex.EncodeToString(sum[:])
}

// EOF: "descriptor.go"

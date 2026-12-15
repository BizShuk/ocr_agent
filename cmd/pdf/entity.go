package pdf

import (
	"fmt"
	"strings"

	"github.com/mitchellh/go-homedir"
	"github.com/spf13/viper"
)

// ENTITIES_KEY 是 settings.json 中機構解密規則清單的位置.
const ENTITIES_KEY = "pdf.entities"

// Entity 是一家機構 (銀行, 保險) 的解密規則: 資料夾, 檔名 glob, 以及存放密碼的環境變數名稱.
type Entity struct {
	Name        string `mapstructure:"name"`
	RootDir     string `mapstructure:"root_dir"`
	Filename    string `mapstructure:"filename"`
	PasswordEnv string `mapstructure:"password_env"`
}

// Password 以 PasswordEnv 為 key 讀取密碼 (OS env 或 ~/.config/ocr_agent/.env); 未設定時 ok 為 false.
func (e Entity) Password() (password string, ok bool) {
	if e.PasswordEnv == "" {
		return "", false
	}
	password = viper.GetString(strings.ToLower(e.PasswordEnv))
	return password, password != ""
}

// LoadEntities 從 viper 讀出 pdf.entities 並展開每個 root_dir 的 ~.
func LoadEntities() ([]Entity, error) {
	var entities []Entity
	if err := viper.UnmarshalKey(ENTITIES_KEY, &entities); err != nil {
		return nil, fmt.Errorf("parse %s: %w", ENTITIES_KEY, err)
	}
	if len(entities) == 0 {
		return nil, fmt.Errorf("settings has no %s; run `ocr_agent config default` to seed settings.json", ENTITIES_KEY)
	}
	for i := range entities {
		if entities[i].RootDir == "" {
			return nil, fmt.Errorf("entity %q missing root_dir", entities[i].Name)
		}
		root, err := homedir.Expand(entities[i].RootDir)
		if err != nil {
			return nil, fmt.Errorf("expand root_dir %q for entity %q: %w", entities[i].RootDir, entities[i].Name, err)
		}
		entities[i].RootDir = root
	}
	return entities, nil
}

// SelectEntities 回傳名稱相符的 entity; name 為空時回傳全部.
func SelectEntities(entities []Entity, name string) ([]Entity, error) {
	if name == "" {
		return entities, nil
	}
	for _, e := range entities {
		if strings.EqualFold(e.Name, name) {
			return []Entity{e}, nil
		}
	}
	return nil, fmt.Errorf("entity %q not found in %s", name, ENTITIES_KEY)
}

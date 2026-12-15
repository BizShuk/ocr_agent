package pdf

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadEntities(t *testing.T) {
	home, err := os.UserHomeDir()
	require.NoError(t, err)

	viper.Reset()
	viper.SetConfigType("json")
	require.NoError(t, viper.ReadConfig(strings.NewReader(`{"pdf": {
		"entities": [
			{"name": "ctbc", "root_dir": "~/Downloads/bank-estatements/中國信託_CTBC", "filename": "*.pdf", "password_env": "PDF_TW_ID"},
			{"name": "esun", "root_dir": "/abs/dir", "filename": "*.pdf", "password_env": "PDF_TW_ID"}
		]
	}}`)))

	entities, err := LoadEntities()
	require.NoError(t, err)
	require.Len(t, entities, 2)
	assert.Equal(t, filepath.Join(home, "Downloads/bank-estatements/中國信託_CTBC"), entities[0].RootDir)
	assert.Equal(t, "/abs/dir", entities[1].RootDir)
}

func TestLoadEntitiesErrors(t *testing.T) {
	viper.Reset()
	viper.SetConfigType("json")
	require.NoError(t, viper.ReadConfig(strings.NewReader(`{"pdf": {"entities": []}}`)))
	_, err := LoadEntities()
	assert.Error(t, err)

	viper.Reset()
	viper.SetConfigType("json")
	require.NoError(t, viper.ReadConfig(strings.NewReader(`{"pdf": {"entities": [{"name": "ctbc"}]}}`)))
	_, err = LoadEntities()
	assert.Error(t, err)
}

func TestSelectEntities(t *testing.T) {
	entities := []Entity{{Name: "ctbc"}, {Name: "esun"}}
	got, err := SelectEntities(entities, "ESUN")
	require.NoError(t, err)
	assert.Equal(t, []Entity{{Name: "esun"}}, got)
	_, err = SelectEntities(entities, "nope")
	assert.Error(t, err)
}

func TestEntityPasswordFromEnv(t *testing.T) {
	viper.Reset()
	viper.AutomaticEnv()
	t.Setenv("PDF_TEST_PASSWORD", "A123456789")
	pw, ok := Entity{PasswordEnv: "PDF_TEST_PASSWORD"}.Password()
	assert.True(t, ok)
	assert.Equal(t, "A123456789", pw)
	_, ok = Entity{PasswordEnv: "PDF_UNSET_PASSWORD"}.Password()
	assert.False(t, ok)
}

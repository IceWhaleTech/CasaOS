package service

import (
	"testing"

	"github.com/IceWhaleTech/CasaOS/pkg/sqlite"
	model2 "github.com/IceWhaleTech/CasaOS/service/model"
	"github.com/stretchr/testify/require"
)

func TestGetSharesByNameIgnoresCase(t *testing.T) {
	db := sqlite.GetDb(t.TempDir())
	require.NoError(t, db.Create(&model2.SharesDBModel{Name: "Photos", Path: "/DATA/Photos"}).Error)
	shares := &sharesStruct{db: db}
	require.Len(t, shares.GetSharesByName("photos"), 1)
	require.Empty(t, shares.GetSharesByName("photo"))
}

package main

import (
	"io/fs"
	"os"
	"os/user"
	"reflect"
	"strconv"
)

func fileRights(path string, mode fs.FileMode) string {
	rights := mode.String()
	if hasExtendedAttributes(path) {
		rights += "@"
	}
	return rights
}

func fileOwner(info os.FileInfo) string {
	if info == nil || info.Sys() == nil {
		return "—"
	}
	value := reflect.ValueOf(info.Sys())
	if value.Kind() == reflect.Pointer {
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return "—"
	}
	uid := value.FieldByName("Uid")
	if !uid.IsValid() || !uid.CanUint() {
		return "—"
	}
	id := strconv.FormatUint(uid.Uint(), 10)
	account, err := user.LookupId(id)
	if err == nil && account.Username != "" {
		return account.Username
	}
	return id
}

package app

import (
	"reflect"
	"testing"
)

func TestTextosPTCompleto(t *testing.T) {
	v := reflect.ValueOf(textosPT())
	for i := 0; i < v.NumField(); i++ {
		if v.Field(i).Kind() == reflect.String && v.Field(i).String() == "" {
			t.Errorf("campo %s vazio em PT", v.Type().Field(i).Name)
		}
	}
}

func TestVerbos(t *testing.T) {
	casos := map[string]string{
		"sem nada":        "",
		"Erro %v e %s":    "%v%s",
		"100%% feito %d":  "%d",
		"%s no fim":       "%s",
	}
	for in, quer := range casos {
		if got := verbos(in); got != quer {
			t.Errorf("verbos(%q) = %q, quero %q", in, got, quer)
		}
	}
}

func TestTextosENVerbosBatem(t *testing.T) {
	pt, en := reflect.ValueOf(textosPT()), reflect.ValueOf(textosEN())
	for i := 0; i < pt.NumField(); i++ {
		if pt.Field(i).Kind() != reflect.String {
			continue
		}
		nome := pt.Type().Field(i).Name
		if en.Field(i).String() == "" {
			t.Errorf("campo %s vazio em EN", nome)
		}
		if verbos(pt.Field(i).String()) != verbos(en.Field(i).String()) {
			t.Errorf("campo %s: verbos PT %q != EN %q", nome, verbos(pt.Field(i).String()), verbos(en.Field(i).String()))
		}
	}
}

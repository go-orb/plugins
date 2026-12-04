package slicemap

import (
	"cmp"
	"strconv"
	"testing"

	"github.com/go-orb/go-orb/util/slicemap"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testKeyCom     = "com"
	testKeyExample = "example"
	testKeyService = "service"
	testKeyAddress = "address"
	testKeyOne     = "one"
	testKeyTwo     = "two"
	testKeyThree   = "three"
)

type sliceTest[T cmp.Ordered] struct {
	Array    []T
	Query    []T
	Expected []bool
}

type lookupTest struct {
	Map      map[string]any
	Query    [][]string
	Expected []any
}

type setValueTest struct {
	Input    map[string]any
	Path     []string
	Value    any
	Expected map[string]any
}

var (
	setValueTests = []setValueTest{
		{
			Input: map[string]any{},
			Path:  []string{"my", "custom", "value"},
			Value: 69,
			Expected: map[string]any{"my": map[string]any{
				"custom": map[string]any{
					"value": 69,
				},
			},
			},
		},
		{
			Input: map[string]any{
				testKeyCom: map[string]any{
					testKeyExample: map[string]any{
						testKeyService: map[string]any{
							testKeyAddress: ":5050",
						},
					},
				},
			},
			Path:  []string{testKeyCom, testKeyExample, testKeyService, testKeyAddress},
			Value: ":8080",
			Expected: map[string]any{
				testKeyCom: map[string]any{
					testKeyExample: map[string]any{
						testKeyService: map[string]any{
							testKeyAddress: ":8080",
						},
					},
				},
			},
		},
	}

	sliceTests = []sliceTest[string]{
		{
			Array:    []string{testKeyOne, testKeyTwo, testKeyThree, "1", "2", "3"},
			Query:    []string{testKeyOne, "five", "1"},
			Expected: []bool{true, false, true},
		},
	}

	mapTests = []lookupTest{
		{
			Map: map[string]any{
				testKeyOne: map[string]any{
					testKeyTwo: map[string]any{
						testKeyThree: map[string]any{
							"int":    1,
							"string": "myfield",
						},
						"twoA": map[string]any{
							"field": 5,
						},
					},
				},
			},
			Query: [][]string{
				{testKeyOne, testKeyTwo, testKeyThree, "int"},
				{testKeyOne, testKeyTwo, testKeyThree, "string"},
				{testKeyOne, testKeyTwo, "twoA"},
				{testKeyOne, testKeyTwo, "twoB"},
			},
			Expected: []any{
				1,
				"myfield",
				map[string]any{
					"field": 5,
				},
				nil,
			},
		},
	}
)

func TestSlice(t *testing.T) {
	for i, test := range sliceTests {
		t.Run("SliceTest"+strconv.Itoa(i), func(t *testing.T) {
			for q, query := range test.Query {
				assert.Equal(t, slicemap.In(test.Array, query), test.Expected[q])
			}
		})
	}
}

func TestLookup(t *testing.T) {
	for i, test := range mapTests {
		t.Run("MapTest"+strconv.Itoa(i), func(t *testing.T) {
			for q, query := range test.Query {
				v, err := slicemap.Lookup(test.Map, query)
				if test.Expected[q] == nil {
					require.Error(t, err)
				} else {
					require.NoError(t, err)
				}
				assert.Equal(t, test.Expected[q], v)
			}
		})
	}
}

func TestSetValue(t *testing.T) {
	for i, test := range setValueTests {
		t.Run("SetValueTest"+strconv.Itoa(i), func(t *testing.T) {
			slicemap.SetValue(test.Input, test.Path, test.Value)
			assert.Equal(t, test.Expected, test.Input)
		})
	}
}

func TestGet(t *testing.T) {
	a := map[string]any{
		testKeyOne: 5,
		testKeyTwo: 5,
	}

	val, ok := slicemap.Get[int](a, testKeyOne)
	assert.True(t, ok)
	assert.Equal(t, 5, val)

	_, ok = slicemap.Get[string](a, testKeyTwo)
	assert.False(t, ok)

	_, ok = slicemap.Get[string](a, testKeyThree)
	assert.False(t, ok)
}

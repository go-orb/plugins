package test

import (
	"testing"

	"github.com/go-orb/go-orb/config"
	"github.com/stretchr/testify/require"
)

func TestHasKey(t *testing.T) {
	datas := []map[string]any{
		{
			testKeyCom: map[string]any{
				testKeyTest: map[string]any{
					"registry": map[string]any{
						testKeyPlugin: "mdns",
					},
				},
			},
		},
		{
			testKeyCom: map[string]any{
				testKeyTest: map[string]any{
					testKeyClient: map[string]any{
						testKeyPlugin: "orb",
						"middlewares": []map[string]any{
							{
								testKeyName:   "m1",
								testKeyPlugin: "log",
							},
							{
								testKeyName:   "m2",
								testKeyPlugin: "trace",
							},
						},
					},
				},
			},
		},
	}

	data := map[string]any{}
	for _, d := range datas {
		require.NoError(t, config.Merge(&data, d))
	}

	require.True(t, config.HasKey[[]map[string]any]([]string{testKeyCom, testKeyTest, testKeyClient}, "middlewares", data),
		"Should have key com.test.client.middlewares",
	)
	require.False(t, config.HasKey[[]map[string]any](
		[]string{testKeyCom, testKeyTest, testKeyClient}, "middlewares2", data),
		"Should not have com.test.client.middlewares2",
	)
}

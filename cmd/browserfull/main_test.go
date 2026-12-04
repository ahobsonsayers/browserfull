package main

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRootCommandRun(t *testing.T) {
	err := rootCmd.Run(context.Background(), []string{"browserfull"})
	require.NoError(t, err)
}

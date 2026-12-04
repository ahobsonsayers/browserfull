package main

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRootCommandHelp(t *testing.T) {
	err := rootCmd.Run(context.Background(), []string{"browserfull", "--help"})
	require.NoError(t, err)
}

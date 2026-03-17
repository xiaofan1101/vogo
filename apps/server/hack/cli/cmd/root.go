package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "vogo-gen",
	Short: "Vogo 代码生成器",
}

var genCmd = &cobra.Command{
	Use:   "gen",
	Short: "生成代码",
}

func init() {
	rootCmd.AddCommand(genCmd)
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

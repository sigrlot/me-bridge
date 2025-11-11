package main

import (
	"fmt"
)

func main() {
	// 示例 1: BSC 到 ME 的跨链转账
	// fmt.Println("=== BSC to ME Transaction Example ===")
	// fmt.Println()

	// err := BscToMeTransactionExample()
	// if err != nil {
	// 	fmt.Printf("\n❌ BSC to ME Error: %v\n", err)
	// 	return
	// }

	// fmt.Println("\n✅ BSC to ME transaction completed successfully!")
	// fmt.Println()

	// 示例 2: ME 到 BSC 的跨链转账
	fmt.Println("\n=== ME to BSC Transaction Example ===")
	fmt.Println()

	err := MeToBscTransactionExample()
	if err != nil {
		fmt.Printf("\n❌ ME to BSC Error: %v\n", err)
		return
	}

	fmt.Println("\n✅ All transactions completed successfully!")
}

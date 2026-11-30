// SPDX-License-Identifier: Apache-2.0
package main

import "os"

func main() {
	if err := recordLive(); err != nil {
		os.Exit(1)
	}
}

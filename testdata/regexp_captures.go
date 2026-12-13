package main

import (
	"fmt"
	"regexp"
)

func main() {
	re := regexp.MustCompile(`a(x*)b`)
	fmt.Println("FindString:", re.FindString("-ab-axxb-"))
	fmt.Println("FindStringIndex:", re.FindStringIndex("-ab-axxb-"))
	fmt.Println("FindStringSubmatch:", re.FindStringSubmatch("-ab-axxb-"))
	fmt.Println("FindAllStringSubmatchIndex:", re.FindAllStringSubmatchIndex("-ab-axxb-", -1))
	fmt.Println("ReplaceAllString:", re.ReplaceAllString("-ab-axxb-", "${1}W"))
}

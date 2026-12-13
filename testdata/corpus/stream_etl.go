// Corpus #2: Streaming CSV -> JSON ETL transformer using unmodified stdlib.
package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

type Record struct {
	Name  string `json:"name"`
	Dept  string `json:"dept"`
	Score int    `json:"score"`
}

func main() {
	in := "name,dept,score\nAlice,eng,95\nBob,ops,88\nCarol,eng,99\nDave,sec,91\n"
	r := csv.NewReader(strings.NewReader(in))
	rows, err := r.ReadAll()
	if err != nil {
		fmt.Println("err:", err.Error())
		return
	}
	var out []Record
	for i := 1; i < len(rows); i++ {
		sc, _ := strconv.Atoi(rows[i][2])
		if sc >= 90 {
			out = append(out, Record{Name: rows[i][0], Dept: rows[i][1], Score: sc})
		}
	}
	b, err := json.Marshal(out)
	if err != nil {
		fmt.Println("json err:", err.Error())
		return
	}
	var round []Record
	_ = json.Unmarshal(b, &round)
	sum := 0
	for _, rec := range round {
		sum += rec.Score
	}
	fmt.Println(string(b))
	fmt.Println("kept:", len(round), "sum:", sum)
}

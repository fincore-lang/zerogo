// FinCore Parity #5 (Go): shared aliased DAG/graph where multiple parents point to one child.
package main

type Node struct {
	Val   int64
	Left  *Node
	Right *Node
}

func sumDAG(n *Node) int64 {
	if n == nil {
		return 0
	}
	return n.Val + sumDAG(n.Left) + sumDAG(n.Right)
}

func main() {
	shared := &Node{Val: 10}
	left := &Node{Val: 20, Right: shared}
	right := &Node{Val: 30, Left: shared}
	root := &Node{Val: 40, Left: left, Right: right}
	println(sumDAG(root))
}

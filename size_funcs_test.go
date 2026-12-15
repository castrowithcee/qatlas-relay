package main

import (
	"go/ast"
	"go/parser"
	"go/token"
)

// goFunc is one measured function; key is "<path>:<name>" with the receiver type in the name.
type goFunc struct {
	key        string
	lines      int
	complexity int
}

// goFuncs measures the functions of one Go file. generated is true for a file marked as generated, which has
// no functions here. A closure counts to the function around it.
func goFuncs(path string, src []byte) (funcs []goFunc, generated bool, err error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, parser.ParseComments)
	if err != nil {
		return nil, false, err
	}
	if ast.IsGenerated(f) {
		return nil, true, nil
	}
	for _, decl := range f.Decls {
		if fd, ok := decl.(*ast.FuncDecl); ok {
			funcs = append(funcs, goFunc{
				key:        path + ":" + goFuncName(fd),
				lines:      fset.Position(fd.End()).Line - fset.Position(fd.Pos()).Line + 1,
				complexity: goComplexity(fd),
			})
		}
	}
	return funcs, false, nil
}

func goFuncName(fd *ast.FuncDecl) string {
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return fd.Name.Name
	}
	t := fd.Recv.List[0].Type
	for {
		switch x := t.(type) {
		case *ast.StarExpr:
			t = x.X
		case *ast.IndexExpr:
			t = x.X
		case *ast.IndexListExpr:
			t = x.X
		case *ast.Ident:
			return x.Name + "." + fd.Name.Name
		default:
			return "?." + fd.Name.Name
		}
	}
}

// goComplexity counts like gocyclo: 1 plus branches, non-default cases and short-circuit operators.
func goComplexity(fd *ast.FuncDecl) int {
	c := 1
	ast.Inspect(fd, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt:
			c++
		case *ast.CaseClause:
			if x.List != nil {
				c++
			}
		case *ast.CommClause:
			if x.Comm != nil {
				c++
			}
		case *ast.BinaryExpr:
			if x.Op == token.LAND || x.Op == token.LOR {
				c++
			}
		}
		return true
	})
	return c
}

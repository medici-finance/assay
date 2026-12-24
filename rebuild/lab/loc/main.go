package main
// loc: counts total/comment/blank/code lines, plus lines consisting solely of string-literal content and tokens
import ("bufio";"fmt";"go/scanner";"go/token";"os";"strings")
func main(){ var tot,blank,com,code,strl,errl,brace int; var toks,strBytes int
 sc:=bufio.NewScanner(os.Stdin); for sc.Scan(){ b,e:=os.ReadFile(sc.Text()); if e!=nil{continue}
 lines:=strings.Split(strings.TrimSuffix(string(b),"\n"),"\n"); has:=make([]int,len(lines)+2)
 fs:=token.NewFileSet(); f:=fs.AddFile("x",-1,len(b)); var s scanner.Scanner; s.Init(f,b,nil,0)
 for{ p,t,l:=s.Scan(); if t==token.EOF{break}; if t==token.SEMICOLON&&l=="\n"{continue}; toks++; n:=f.Line(p); c:=strings.Count(l,"\n"); if t==token.STRING{strBytes+=len(l)}
  for i:=n;i<=n+c&&i<len(has);i++{ if t==token.STRING{has[i]|=2}else if t==token.ADD||t==token.COMMA||t==token.LPAREN||t==token.RPAREN{has[i]|=4}else{has[i]|=1}}}
 for i,l:=range lines{ tot++; t:=strings.TrimSpace(l); h:=has[i+1]; switch{case h==0&&t=="":blank++; case h==0:com++; default:code++; if h&2!=0&&h&1==0{strl++}; if t=="}"||t==")"||t=="})"||t=="},"{brace++}; if strings.HasPrefix(t,"if err != nil"){errl++}}}}
 fmt.Printf("total=%d code=%d comment=%d blank=%d strOnly=%d closers=%d iferr=%d tokens=%d strBytes=%d\n",tot,code,com,blank,strl,brace,errl,toks,strBytes)}

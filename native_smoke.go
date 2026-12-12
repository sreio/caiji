//go:build desktop && smoketest

package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"time"

	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

// 此文件只在显式构建集成测试程序时启用。强制使用隔离目录，不读写正式票夹。
func init() {
	dir, err := os.MkdirTemp("", "caiji-native-")
	if err != nil {
		panic(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	os.Args = []string{os.Args[0], "-addr", l.Addr().String(), "-data", dir, "-no-sync"}
	l.Close()
	onDesktopReady = func(c context.Context) {
		go func() { time.Sleep(35 * time.Second); fmt.Println("WebView timeout"); os.Exit(2) }()
		wr.WindowExecJS(c, `(async function(){
 const wait = async (fn) => {
   for (let i=0;i<100;i++){if(fn())return;await new Promise(r=>setTimeout(r,100))}
   throw Error('timeout')
 }
 const click = (text) => Array.from(document.querySelectorAll('button')).find(b=>b.textContent.trim()===text).click()
 let stage=1
 try{
 await wait(()=>document.querySelectorAll('.hero-balls .ball').length===7)
 const web = document.querySelector('button[aria-label="打开网页版"]')
 const address = await window.go.main.Desktop.Address()
 const original = window.runtime.BrowserOpenURL
 let opened
 window.runtime.BrowserOpenURL = url => {opened=url}
 try {web.click()} finally {window.runtime.BrowserOpenURL=original}
 if(!address.startsWith('http://127.0.0.1:') || opened!==address) throw Error('web address')
 stage=2
 click('大乐透')
 await wait(()=>document.querySelector('.hero h2')?.textContent.includes('大乐透'))
 stage=3
 click('数据分析')
 await wait(()=>document.querySelector('.chart canvas'))
 stage=4
 click('历史实验')
 await wait(()=>document.body.textContent.includes('运行实验'))
 click('运行实验')
 await wait(()=>document.body.textContent.includes('历史命中分布'))
 stage=5
 click('设置')
 await wait(()=>document.querySelector('.settings .source'))
 stage=6
 click('开奖大厅')
 await wait(()=>document.querySelector('.hero-balls'))
 const issue=document.querySelector('.hero h2').textContent.match(/\d{5}/)[0]
 const balls=Array.from(document.querySelectorAll('.hero-balls .ball')).map(x=>x.textContent)
 const fill=(el,val)=>{el.value=val;el.dispatchEvent(new Event('input',{bubbles:true}))}
 click('录入彩票')
 await wait(()=>document.querySelectorAll('input[type=password]').length===2)
 const pw=Array.from(crypto.getRandomValues(new Uint32Array(4))).join('')
 for (const el of document.querySelectorAll('input[type=password]'))fill(el,pw)
 click('创建私人账户')
 stage=7
 await wait(()=>document.querySelector('textarea.numbers'))
 fill(document.querySelector('input[list=recent]'),issue)
 fill(document.querySelector('textarea.numbers'),balls.join(' '))
 click('确认已购，保存到票夹')
 await wait(()=>document.querySelector('.ticket .outcome')?.textContent.includes('一等奖'))
 await window.go.main.Desktop.SmokeResult(0)
 }catch{await window.go.main.Desktop.SmokeResult(stage)}
 })()`)
	}
}

func (d *Desktop) SmokeResult(code int) {
	if code != 0 {
		fmt.Println("WebView failed at stage", code)
		os.Exit(code)
	}
	fmt.Println("PASS native WebView: bridge, web shortcut, draws, navigation, chart, historical experiment, settings, login, save, prize")
	wr.Quit(d.ctx)
}

package main

const pageStyleCSS = `:root{color-scheme:light dark;--bg:#fbfaf7;--fg:#1b1a17;--card:#fff;--line:#e3e0d8;--muted:#6b6860;--accent:#8a5a2b;--recfg:#12603a;--recbg:#e3f3e9;--bnfg:#8c3b12;--bnbg:#fbe9de;--cnc:#8c3b12;--grid:#cfcbc1}
@media (prefers-color-scheme:dark){:root{--bg:#131310;--fg:#eae7e0;--card:#1d1d18;--line:#34332c;--muted:#a09c92;--accent:#d9a066;--recfg:#8ad9ac;--recbg:#1b3327;--bnfg:#f0a97a;--bnbg:#3a2317;--cnc:#f0a97a;--grid:#4a483f}}
*{box-sizing:border-box}
body{margin:0;padding:2rem 1rem;background:var(--bg);color:var(--fg);font:16px/1.55 ui-sans-serif,system-ui,-apple-system,"Segoe UI",Roboto,Helvetica,Arial,sans-serif}
main{max-width:54rem;margin:0 auto}
h1{font-size:1.5rem;margin:0 0 .25rem}
p.meta{margin:0 0 2rem;color:var(--muted);font-size:.85rem}
article.card{background:var(--card);border:1px solid var(--line);border-radius:10px;padding:1.1rem 1.25rem;margin:0 0 1.25rem}
article.card h2{font-size:1.05rem;margin:0 0 .1rem;font-weight:650}
article.card h2 a{color:var(--accent);text-decoration:none}
article.card h2 a:hover{text-decoration:underline}
p.title{margin:0 0 .9rem;color:var(--muted);font-size:.9rem}
h3{font-size:.72rem;letter-spacing:.09em;text-transform:uppercase;color:var(--muted);margin:1rem 0 .35rem;font-weight:700}
ul{margin:0;padding-left:1.15rem}
ul li{margin:.15rem 0}
ul.opts{list-style:none;padding-left:0}
ul.opts li{margin:.3rem 0}
span.rec{color:var(--recfg);background:var(--recbg);border-radius:999px;padding:.05rem .5rem;font-size:.72rem;font-weight:700;white-space:nowrap}
p.unread{color:var(--accent);font-weight:600}
p.cls{color:var(--muted);font-size:.82rem;margin:0 0 .8rem}
p.empty{color:var(--muted)}
section.flow-sec{background:var(--card);border:1px solid var(--line);border-radius:10px;padding:1.1rem 1.25rem;margin:2rem 0 1.25rem}
section.flow-sec h2{font-size:1.15rem;margin:0 0 .2rem}
svg.flow{display:block;width:100%;height:auto;margin:.9rem 0 .3rem;overflow:visible}
svg.flow .box{fill:var(--bg);stroke:var(--line);stroke-width:1.2}
svg.flow .box.bneck{stroke:var(--bnfg);stroke-width:2.4;fill:var(--bnbg)}
svg.flow .box.blind{stroke:var(--cnc);stroke-dasharray:5 4;fill:none}
svg.flow .box.na{stroke:var(--line);stroke-dasharray:2 4;fill:none}
svg.flow text{font:11px ui-sans-serif,system-ui,sans-serif;fill:var(--fg)}
svg.flow .st{font-size:10.5px;fill:var(--muted);text-anchor:middle;letter-spacing:.03em}
svg.flow .ct{font-size:21px;font-weight:700;text-anchor:middle}
svg.flow .cnc{font-size:9.5px;fill:var(--cnc);text-anchor:middle;font-weight:700}
svg.flow .nat{font-size:9.5px;fill:var(--muted);text-anchor:middle}
svg.flow .sub{font-size:9.5px;fill:var(--muted);text-anchor:middle}
svg.flow .tag{font-size:9px;fill:var(--bnfg);text-anchor:middle;font-weight:700;letter-spacing:.06em}
svg.flow .cell{font-size:11px;fill:var(--muted);font-weight:600}
svg.flow .arr{stroke:var(--grid);fill:none}
svg.flow .arr.dash{stroke-dasharray:4 4}
svg.flow .ahp{fill:var(--grid);stroke:none}
svg.flow .wt{font-size:9px;fill:var(--muted);text-anchor:middle}
div.scroll{overflow-x:auto;margin:.5rem 0 .2rem}
table{border-collapse:collapse;width:100%;font-size:.82rem}
caption{caption-side:top;text-align:left;color:var(--muted);font-size:.76rem;padding:.2rem 0 .4rem}
th,td{border-bottom:1px solid var(--line);padding:.3rem .5rem;text-align:left;vertical-align:top}
thead th{color:var(--muted);font-size:.72rem;text-transform:uppercase;letter-spacing:.06em}
td.n,th.n{text-align:right;font-variant-numeric:tabular-nums;white-space:nowrap}
td.src{color:var(--muted);font-size:.74rem}
tr.bn th,tr.bn td{background:var(--bnbg)}
tr.bn span.rec{color:var(--bnfg);background:transparent;padding:0}
span.cncx{color:var(--cnc);font-weight:600}
span.nax{color:var(--muted)}
span.sha{color:var(--muted);font-weight:400;font-size:.78rem}
p.legend,p.flowmeta{color:var(--muted);font-size:.78rem;margin:.35rem 0}
p.advice{margin:.5rem 0 .2rem;font-size:.88rem}
p.honest{color:var(--muted);font-size:.78rem;font-style:italic;margin:.9rem 0 0;border-top:1px solid var(--line);padding-top:.7rem}
ul.cnclist li{color:var(--cnc)}`

import{g as e}from"./vendor-heroui-D36xRU3Y.js";import{p as r}from"./vendor-icons-NpcRPda2.js";import{o}from"./i18n-WWokmR7t.js";import{t}from"./vendor-react-lpUQQXDq.js";var i=t();function a({scene:t,prompt:a,context:n,label:s,size:c=`sm`,className:l=``}){let{t:u}=o();return i.jsxs(e,{size:c,variant:`outline`,className:l,onPress:()=>function(e,r,o){window.dispatchEvent(new CustomEvent(`panel:ai-analyze`,{detail:{scene:e,prompt:o?`${r}

\`\`\`
${o.slice(-6e3)}
\`\`\``:r}}))}(t,a,n),children:[i.jsx(r,{className:`w-3.5 h-3.5 mr-1`}),i.jsx(`span`,{children:s||u(`AI 分析`,`AI Analyze`)})]})}export{a as t};
import{h as e}from"./vendor-heroui-D5knDrt_.js";import{p as r}from"./vendor-icons-CXUACP-I.js";import{E as n}from"./UiPrimitives-4O26emlb.js";import{t}from"./vendor-react-lpUQQXDq.js";var i=t();function a({scene:t,prompt:a,context:o,label:s,size:c=`sm`,className:l=``}){let{t:u}=n();return i.jsxs(e,{size:c,variant:`outline`,className:l,onPress:()=>function(e,r,n){window.dispatchEvent(new CustomEvent(`panel:ai-analyze`,{detail:{scene:e,prompt:n?`${r}

\`\`\`
${n.slice(-6e3)}
\`\`\``:r}}))}(t,a,o),children:[i.jsx(r,{className:`w-3.5 h-3.5 mr-1`}),i.jsx(`span`,{children:s||u(`AI 分析`,`AI Analyze`)})]})}export{a as t};
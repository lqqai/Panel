import{j as t,B as l}from"./vendor-heroui-DH6ddy4D.js";import{u as m}from"./index-B7bDMnkk.js";import{d as p}from"./vendor-icons-Dy6u2j3G.js";function u(a,n,s){window.dispatchEvent(new CustomEvent("panel:ai-analyze",{detail:{scene:a,prompt:s?`${n}

\`\`\`
${s.slice(-6e3)}
\`\`\``:n}}))}function f({scene:a,prompt:n,context:s,label:e,size:i="sm",className:o=""}){const{t:r}=m();return t.jsxs(l,{size:i,variant:"outline",className:o,onPress:()=>u(a,n,s),children:[t.jsx(p,{className:"w-3.5 h-3.5 mr-1"}),t.jsx("span",{children:e||r("AI 分析","AI Analyze")})]})}export{f as A};

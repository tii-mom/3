<template>
  <!-- An exploded isometric assembly. Keep coordinates in SVG space so it scales
       with the adjacent type and does not require a canvas or animation loop. -->
  <svg class="gateway-model" viewBox="0 0 620 440" aria-hidden="true" focusable="false">
    <defs>
      <linearGradient id="gw-silver" x1=".05" y1=".1" x2=".87" y2=".94">
        <stop stop-color="#fdfdfc"/><stop offset=".38" stop-color="#dededb"/>
        <stop offset=".66" stop-color="#f8f8f6"/><stop offset="1" stop-color="#bbbcb9"/>
      </linearGradient>
      <linearGradient id="gw-edges">
        <stop stop-color="#92928f"/><stop offset=".08" stop-color="#d0d0cd"/>
        <stop offset=".46" stop-color="#92918e"/><stop offset=".5" stop-color="#f9f9f8"/>
        <stop offset=".55" stop-color="#adadab"/><stop offset=".96" stop-color="#737574"/>
        <stop offset="1" stop-color="#dededb"/>
      </linearGradient>
      <linearGradient id="gw-orange" x2=".98" y2=".52">
        <stop stop-color="#ff9564"/><stop offset=".35" stop-color="#ff551e"/><stop offset="1" stop-color="#bd2d00"/>
      </linearGradient>
      <linearGradient id="gw-copper">
        <stop stop-color="#f84100"/><stop offset=".44" stop-color="#a92902"/>
        <stop offset=".5" stop-color="#ff8852"/><stop offset=".58" stop-color="#ee4000"/><stop offset="1" stop-color="#762204"/>
      </linearGradient>
      <linearGradient id="gw-graphite" y2="1">
        <stop stop-color="#676664"/><stop offset=".53" stop-color="#161615"/><stop offset="1" stop-color="#4a4b4b"/>
      </linearGradient>
      <linearGradient id="gw-side">
        <stop stop-color="#363636"/><stop offset=".45" stop-color="#131313"/>
        <stop offset=".5" stop-color="#484848"/><stop offset=".57" stop-color="#282828"/><stop offset="1" stop-color="#131313"/>
      </linearGradient>
      <pattern id="gw-screen" width="4" height="4" patternUnits="userSpaceOnUse">
        <circle cx="2" cy="2" r=".85" fill="#151515"/>
      </pattern>
      <pattern id="gw-grain" width="2" height="2" patternUnits="userSpaceOnUse">
        <path d="M0 1H2" stroke="#2a2b2c" stroke-width=".38"/>
      </pattern>
      <filter id="gw-shadow" x="-.4" width="1.8" y="-.6" height="2.2">
        <feGaussianBlur stdDeviation="12"/>
      </filter>
      <path id="gw-plate" d="M-201 -7 -14 -102 Q0 -109 14 -102 L201 -7 Q215 0 201 7 L14 102 Q0 109 -14 102 L-201 7 Q-215 0 -201 -7Z"/>
      <path id="gw-edge" d="M-208 0V20Q-208 24 -201 27L-14 122 Q0 129 14 122 L201 27 Q208 24 208 20V0 Q208 4 201 7L14 102Q0 109 -14 102L-201 7Q-208 4 -208 0Z"/>
      <g id="gw-corner">
        <circle r="5" fill="#fff" opacity=".85"/><circle cy="-1" r="4.7" fill="#a9a8a6"/>
        <circle cy="-.5" r="3.55" fill="#dadad8"/><path d="M-1.7 -2 1.7 1M-1.7 1 1.7 -2" stroke="#727273" stroke-width=".85"/>
      </g>
      <g id="gw-network" fill="none" stroke="currentColor">
        <path d="M-90 241H49L123 203H191 M-90 252H60L130 216H180 M-90 263H68L144 224H212 M-90 274H77L150 237H208"/>
        <path d="M-90 160H55L156 211 M-90 149H62L164 201 M-90 138H70L180 194 M-90 127H78L195 187"/>
        <path d="M20 274 68 298H114L193 258 M80 298 128 322H157L208 296"/>
        <circle cx="50" cy="241" r="3" fill="#ff501f" stroke="none"/>
        <circle cx="78" cy="127" r="2.7"/><circle cx="128" cy="322" r="2.7"/>
      </g>
    </defs>
    <g opacity=".45">
      <use href="#gw-network"/><use href="#gw-network" transform="translate(620 0) scale(-1 1)"/>
    </g>
    <path class="gw-stream" d="M-60 161H55L155 212M465 212 560 263H680" stroke="#ff501f" stroke-width="2" fill="none"/>
    <g transform="translate(310 284)">
      <use href="#gw-plate" y="30" fill="#090907" opacity=".34" filter="url(#gw-shadow)"/>
      <use href="#gw-edge" fill="url(#gw-side)" stroke="#1d1c1a" stroke-width=".85"/>
      <use href="#gw-plate" fill="url(#gw-graphite)" stroke="#131312"/>
      <use href="#gw-plate" transform="scale(.94)" fill="none" stroke="#afafac" opacity=".64"/>
      <g transform="matrix(.9 .457 0 1 -181 22)">
        <rect v-for="n in 28" :key="n" :x="n*4.4" width="2.6" height="10" rx="1" fill="#060605" stroke="#484744" stroke-width=".5"/>
      </g>
      <g transform="matrix(.9 -.457 0 1 65 83)">
        <rect width="74" height="8" rx="4" fill="#090909"/>
        <rect v-for="n in 8" :key="n" :x="n*8" y="2.2" width="3" height="3.5" rx=".6" fill="#f86427"/>
      </g>
    </g>
    <g transform="translate(310 222)">
      <use href="#gw-plate" y="42" fill="#090907" opacity=".62" filter="url(#gw-shadow)"/>
      <use href="#gw-edge" fill="url(#gw-copper)" stroke="#963507" stroke-width=".7"/>
      <use href="#gw-plate" fill="url(#gw-orange)" stroke="#ff8d54" stroke-width="1.4"/>
      <use href="#gw-plate" transform="scale(.95)" fill="none" stroke="#ffcba7" stroke-width=".8"/>
      <use href="#gw-plate" transform="scale(.89)" fill="url(#gw-screen)" opacity=".48"/>
      <g transform="matrix(.9 .457 0 1 -166 32)">
        <path d="M0 0H90" stroke="#ff9565"/>
        <path d="M0 5H90" stroke="#80290a"/>
      </g>
      <g transform="matrix(.9 -.457 0 1 44 90)">
        <path d="M0 0H147" stroke="#ffba83" stroke-width="2"/>
      </g>
    </g>
    <g transform="translate(310 148)">
      <use href="#gw-plate" y="45" fill="#531500" opacity=".59" filter="url(#gw-shadow)"/>
      <use href="#gw-edge" fill="url(#gw-edges)" stroke="#868682" stroke-width=".7"/>
      <use href="#gw-plate" fill="url(#gw-silver)" stroke="#abaaab"/>
      <use href="#gw-plate" transform="scale(.986)" fill="url(#gw-grain)" stroke="#fff" stroke-width="2" fill-opacity=".23"/>
      <g transform="matrix(.9 .457 -.9 .457 0 0)">
        <rect x="-103" y="-103" width="206" height="206" rx="9" stroke="#989896" fill="none" stroke-width=".65"/>
        <use v-for="(v,i) of [[-94,-94],[94,-94],[94,94],[-94,94]]" :key="i" href="#gw-corner" :x="v[0]" :y="v[1]"/>
        <rect x="-72" y="-94" width="144" height="16" fill="url(#gw-screen)" opacity=".78"/>
        <image href="/logo.svg" x="-82" y="-25" width="47" height="47"/>
        <text x="-27" y="16" fill="#191918" font-size="48" font-family="Arial, sans-serif" font-weight="800" letter-spacing="-3">3API</text>
        <text x="0" y="42" text-anchor="middle" fill="#555655" font-size="8" letter-spacing="3" font-family="ui-monospace, monospace">API GATEWAY</text>
        <path d="M-72 86H72" stroke="#b7b7b3"/>
      </g>
      <g transform="matrix(.9 .457 0 1 -177 25)">
        <rect width="60" height="8" rx="2" fill="#444"/><rect x="1.5" y="1.5" width="57" height="4" rx="1" fill="#111"/>
        <circle v-for="n in 3" :key="n" :cx="70+n*9" cy="4" r="2.3" fill="#ff5824"/>
      </g>
      <g transform="matrix(.9 -.457 0 1 53 86)">
        <rect v-for="n in 28" :key="n" :x="n*4.4" width="1.8" height="8" rx=".85" fill="#424242"/>
      </g>
    </g>
  </svg>
</template>

<style scoped>
.gateway-model {
  width: 100%;
  display: block;
  color: var(--ui-muted);
  mask-image: linear-gradient(90deg, transparent, black 11% 89%, transparent);
}
.gw-stream { stroke-dasharray: 22 198; }
@media (prefers-reduced-motion: no-preference) {
  .gw-stream { animation: gw-transfer 4s linear infinite; }
}
@keyframes gw-transfer {
  to { stroke-dashoffset: -440; }
}
</style>

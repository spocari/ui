# Fonts

## x8y12pxTheStrongGamer (`x8y12pxTheStrongGamer.ttf`)

The body font of every document: a monospaced pixel
font, 8 pixels wide on a 12-pixel line, with Latin letters and kana (no
kanji). By hicc (患者長ひっく), from the x0y0pxFreeFont site:
https://hicchicc.github.io/00ff/ (file
https://hicchicc.github.io/00ff/x8y12pxTheStrongGamer.ttf, "Version
2018-05-11", SHA-256 a2960f48398aaba9fb10f33aec60ddbb4e4244c813a5fd1cf13916abe7349850).
Copyright (c) 2018, hicc. The file is unchanged.

It is distributed under the site's own licence (独自ライセンス), not the
SIL OFL that some of the author's newer fonts use. The terms as published
on the site when the font was taken (2026-12-02):

> フォントから生成されるデータは全て無償で利用できます。表現する内容・媒体も問いません。
> .ttfファイルを同梱してのゲームリリースや、商用利用も可能です。
>
> 加工・改変・再配布も可能となっていますが、フォントの著作権は放棄しておりません。
> 当サイトで配布するフォント及び改変データの著作権は、全て患者長ひっくが有します。
> 加工・改変の有無に関わらず、フォントの著作者であることを主張することはできません。
> （よって、フォントそのものを販売したり、それに近い行為は違法性が生じますので、これを禁じます。）
>
> フォント利用の際の出典・クレジット表記などは、して頂いても、しなくても、どちらでも構いません。
> いかなる媒体に使用・表記された場合でも、その内容や思想には関知せず、一切の責任を負いません。
> また、万一フォントを利用したことによる損害が生じることがあっても、一切補償しません。
>
> この規約は予告なく変更する場合がありますが、フォントの利用料を請求する変更は行いません。
>
> フォント制作・著作 / Webサイト制作・管理 © 2018-2025 hicc 患者長ひっく

In English (unofficial summary):

- Everything made with the font may be used free of charge, for any
  content and in any medium.
- Games may be released with the .ttf bundled, and commercial use is
  allowed.
- The font may be processed, modified and redistributed, but its copyright
  is not waived: hicc holds the copyright to the font and to modified
  data. Nobody may claim to be the font's author, so selling the font
  itself, or anything close to that, is forbidden.
- Credit is optional.
- The author takes no responsibility for how the font is used and gives
  no compensation for any damage from using it.
- The terms may change without notice, but never to charge for use.

The body font is the first of a chain of fonts (`font.go`): each character
is drawn from the first font in the chain that has it, and which chain is
used depends on the language (`ui.SetLanguage`). All are drawn at size 12,
their design size. The `cjk` package adds more fonts; they are described in
`cjk/fonts/README.md`.

## x8y12pxTheStrongGamer Latin (`x8y12pxTheStrongGamer-latin.ttf`)

The accented Latin letters the body font lacks (À-ÿ, and Turkish Ğ ğ İ ı
Ş ş), second in every chain, after the body font. Made by
`latin.py` (needs fontTools: `pip install fonttools`, then
`python fonts/latin.py`): each letter is the body font's own
base letter with a pixel accent drawn above it (a cedilla in the row
under the baseline), so it matches. A modification of the body font,
distributed under its licence above: the copyright stays hicc's.

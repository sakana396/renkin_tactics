# 試し用の絵を作る道具

`go run ./tools/mkplaceholder [-out ./placeholder-out]` で試し用の PNG を書き出す。出力先の中は `data/alchemy/media/art/` と同じ並び。背景は物語の `story/<ID>.png` とタイトルの `title.png` で、どちらも 48 px 表示に合わせた 1088×832。自軍と敵のユニットは 128×128、肖像は 512×512。

出力先の既定は `./placeholder-out`。`data/alchemy/media` の下を出力先には指定できない。画面への差し込みを試す手順は設計書の 6 章を参照。確認後は試し用の絵を取り除く。 [DES-NG-08](../../docs/03_design/design-ng02-art.md#6-試し用の絵と画像を置いて試す手順)

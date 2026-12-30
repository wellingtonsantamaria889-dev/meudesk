# Desenha o ícone do MeuDesk (precisa de Pillow).
from PIL import Image, ImageDraw
S=1024
i=Image.new('RGBA',(S,S),(0,0,0,0));d=ImageDraw.Draw(i)
d.rounded_rectangle((40,40,984,984),210,fill=(15,107,82))
d.rounded_rectangle((190,250,834,680),56,fill=(255,255,255))
d.rounded_rectangle((250,310,774,620),18,fill=(15,107,82))
d.rounded_rectangle((350,760,674,820),30,fill=(255,255,255))
d.polygon([(440,370),(440,585),(496,535),(585,535)],fill=(255,255,255))
i.save('recursos/icone.ico',sizes=[(n,n) for n in(16,20,24,32,40,48,64,128,256)])

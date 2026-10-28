"""Render the approved Togemon app artwork. Requires Pillow."""
from PIL import Image,ImageDraw
from pathlib import Path
import math,re
root=Path(__file__).resolve().parents[1]/'packaging/brand';root.mkdir(parents=True,exist_ok=True)
def shape(path):
 t=re.findall(r'[MCQLZ]|-?\d+(?:\.\d+)?',path);i=0;out=[];cur=(0,0);start=cur
 def xy():
  nonlocal i
  v=float(t[i]),float(t[i+1]);i+=2;return v
 while i<len(t):
  cmd=t[i];i+=1
  if cmd=='M':cur=xy();start=cur;out.append(cur)
  elif cmd=='L':cur=xy();out.append(cur)
  elif cmd in ['Q','C']:
   a=cur;b=xy();c=xy();end=xy() if cmd=='C' else c
   for j in range(1,41):
    u=j/40;v=1-u
    if cmd=='C':p=(v**3*a[0]+3*v*v*u*b[0]+3*v*u*u*c[0]+u**3*end[0],v**3*a[1]+3*v*v*u*b[1]+3*v*u*u*c[1]+u**3*end[1])
    else:p=(v*v*a[0]+2*v*u*b[0]+u*u*c[0],v*v*a[1]+2*v*u*b[1]+u*u*c[1])
    out.append(p)
   cur=end
  else:out.append(start)
 return out
body='M508 290 C401 289 344 356 334 463 C325 566 349 672 389 728 C404 749 411 767 409 789 Q379 800 376 822 Q377 841 424 840 Q465 842 474 824 L481 768 Q507 755 536 767 L544 824 Q551 842 592 841 Q640 842 641 824 Q639 802 610 790 C608 768 618 746 633 725 C674 663 697 556 684 456 C670 352 613 290 508 290 Z'
leftarm='M359 479 C329 490 299 500 276 483 L258 465 L279 429 L322 445 L367 427 Z'
rightarm='M649 451 L690 428 L710 387 L762 407 L747 457 C727 496 699 506 658 494 Z'
leftglove='M193 444 C169 429 164 398 169 367 C174 331 197 311 229 311 C264 311 285 333 287 365 L286 385 C306 382 317 395 315 413 C312 439 291 452 266 457 L215 454 Z'
rightglove='M751 392 C721 392 701 377 700 354 C699 337 711 326 727 331 L727 310 C727 278 748 259 778 259 C812 259 833 281 836 313 L839 348 C841 374 824 392 799 395 Z'
foot1='M397 746 L459 753 L464 795 L440 817 L389 818 Q377 811 385 801 L404 787 Z'
foot2='M553 754 L618 747 L614 786 L641 803 Q649 815 632 819 L577 818 L553 797 Z'
def mirror_path(path):
 return 'M'+' L'.join(f'{1018-x} {y}' for x,y in shape(path))
rightarm=mirror_path(leftarm)
rightglove=mirror_path(leftglove)
def render(n):
 S=3;im=Image.new('RGBA',(n*S,n*S));d=ImageDraw.Draw(im)
 def xy(x,y):return x*n*S/1024,y*n*S/1024
 def B(b):return tuple(v*n*S/1024 for v in b)
 def poly(p,c):d.polygon([xy(x,y) for x,y in shape(p)],fill=c)
 def stroke(p,c,w=6):
  pts=[xy(x,y) for x,y in shape(p)];ww=max(1,round(w*n*S/1024));d.line(pts,fill=c,width=ww,joint='curve')
  for x,y in [pts[0],pts[-1]]:d.ellipse((x-ww/2,y-ww/2,x+ww/2,y+ww/2),fill=c)
 green=(119,174,64,255);dark=(49,92,45,255);red=(219,64,61,255);shade=(171,45,46,255)
 # Rounded green feet are part of the body silhouette.
 for p in [leftarm,rightarm]:poly(p,green);stroke(p,dark,5)
 poly(body,green);stroke(body,dark,6)
 # A gently lit side and one restrained rib keep the cactus solid at small sizes.
 stroke('M430 325 C372 388 363 492 376 583 C385 655 410 704 441 739',(151,194,82,255),22)
 stroke('M587 326 C643 391 651 491 637 582 C626 655 602 710 574 740',(91,149,53,255),13)
 stroke('M487 312 Q460 364 457 409',(159,196,86,255),6)
 stroke('M558 314 Q587 359 589 406',(91,149,53,255),5)
 stroke('M473 615 Q474 692 494 735',(159,196,86,255),6)
 stroke('M551 616 Q549 694 533 738',(91,149,53,255),5)
 # Characteristic small cactus needles.
 for x,y,a in [(373,395,200),(347,544,190),(340,650,180),(664,535,-10),(677,641,0),(415,323,225),(603,325,-45),(459,365,-110),(573,616,-50),(436,662,155)]:
  rad=math.radians(a);ex=x+19*math.cos(rad);ey=y+19*math.sin(rad)
  stroke(f'M{x} {y}L{ex:.1f} {ey:.1f}',dark,5)
 # Three long crown needles, with no hat or added accessories.
 stroke('M480 300Q466 261 449 245',dark,7)
 stroke('M509 295Q509 253 516 229',dark,7)
 stroke('M539 301Q553 265 573 252',dark,7)
 # The original character is recognisable by its simple dark face openings.
 poly('M421 442 L476 471 C476 511 422 515 421 477 Z',(31,54,32,255))
 poly('M600 442 L545 471 C545 511 599 515 600 477 Z',(31,54,32,255))
 d.ellipse(B((496,530,527,589)),fill=(31,54,32,255))
 # Cloth cuffs and oversized boxing gloves.
 def lowered(p):
  return 'M'+' L'.join(f'{x} {y+35}' for x,y in shape(p))
 for p in [leftglove,rightglove]:poly(lowered(p),red);stroke(lowered(p),shade,6)
 for path,col,w in [('M190 366 Q202 335 231 336',(246,112,91,255),12),('M188 417 Q229 438 277 413',shade,6)]:
  stroke(lowered(path),col,w)
  stroke(lowered(mirror_path(path)),col,w)
 return im.resize((n,n),Image.Resampling.LANCZOS)
icon=Image.new('RGBA',(1024,1024));d=ImageDraw.Draw(icon)
d.rounded_rectangle((80,80,944,944),192,fill=(246,232,197,255))
a=render(1024);icon.alpha_composite(a);icon.save(root/'togemon-app.png')
preview=Image.new('RGB',(1000,560),(238,240,242));d=ImageDraw.Draw(preview)
a=icon.resize((480,480),Image.Resampling.LANCZOS);preview.paste(a,(20,40),a)
d.rounded_rectangle((550,85,955,255),24,fill=(246,232,197))
d.rounded_rectangle((550,305,955,475),24,fill=(34,50,43))
for y in [82,302]:
 for x,n in [(567,176),(762,90),(879,44)]:
  a=render(n);preview.paste(a,(x,y+(176-n)//2),a)
preview.save(root/'togemon-preview.png')

# macOS icon variants, generated from the approved artwork.
icon.save(root/'app-icon.png')
iconset=root/'kSana.iconset'
iconset.mkdir(exist_ok=True)
for points in [16,32,128,256,512]:
 for ratio in [1,2]:
  suffix='@2x' if ratio==2 else ''
  icon.resize((points*ratio,points*ratio),Image.Resampling.LANCZOS).save(iconset/f'icon_{points}x{points}{suffix}.png')

# Monochrome menu-bar template. Retain only the silhouette and face openings.
tray = Image.new('RGBA', (1024, 1024))
td = ImageDraw.Draw(tray)
for path in [leftarm, rightarm, body]:
 td.polygon(shape(path), fill=(0,0,0,255))
for path in [leftglove,rightglove]:
 td.polygon([(x,y+35) for x,y in shape(path)],fill=(0,0,0,255))
for path in ['M480 305 L459 259','M509 302 L509 245','M539 305 L562 259']:
 td.line(shape(path),fill=(0,0,0,255),width=23)
for path in ['M406 431 L478 465 C478 515 406 515 406 471 Z','M612 431 L540 465 C540 515 612 515 612 471 Z']:
 td.polygon(shape(path),fill=(0,0,0,0))
td.ellipse((486,537,532,608),fill=(0,0,0,0))
tray=tray.crop((145,215,873,865)).resize((64,58),Image.Resampling.LANCZOS)
assets=root.parents[1]/'internal/app/assets/brand'
assets.mkdir(parents=True,exist_ok=True)
tray.save(assets/'tray.png')
# Preview at actual menu-bar size, in both appearances.
board=Image.new('RGB',(600,160),(242,242,242))
bd=ImageDraw.Draw(board);bd.rectangle((300,0,600,160),fill=(32,32,32))
for x,ink in [(141,(0,0,0,255)),(441,(255,255,255,255))]:
 small=Image.new('RGBA',tray.size,ink);small.putalpha(tray.getchannel('A'))
 small=small.resize((40,36),Image.Resampling.LANCZOS)
 board.paste(small,(x-20,62),small)
board.save(root/'tray-preview.png')

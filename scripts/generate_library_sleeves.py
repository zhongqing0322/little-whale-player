"""Original, offline illustrated sleeves for the visual regression gallery.
No network, no music, no third-party imagery. Only run to regenerate testdata.
Each illustration is generated at 720px and saved as a small JPEG.
"""
from pathlib import Path
import math, random
import numpy as np
from PIL import Image, ImageDraw as ID, ImageFont, ImageFilter
N=720
out=Path(__file__).resolve().parent.parent/'internal/app/testdata/library-sleeves'
out.mkdir(parents=True,exist_ok=True)
names=['Tidal Observatory','After Hours','Letters Orbit','Summer Glass','Ridgeline','Marigold','Paper Wings','Echo Machine','Mint Soda','Pacific Line','Echo Soundings','The Last Tram']
def lerp(a,b,t): return tuple(round(x+(y-x)*max(0,min(1,t))) for x,y in zip(C(a),C(b)))
def C(h):
    if isinstance(h,str): h=h.strip('#');return tuple(int(h[i:i+2],16) for i in (0,2,4))
    return h
def font(s,size):
    try:return ImageFont.truetype({'serif':'georgia.ttf','bold':'georgiab.ttf','ital':'georgiai.ttf','sans':'segoeui.ttf','mono':'consola.ttf'}[s],size)
    except OSError:return ImageFont.load_default(size=size)
def txt(x,y,t,sz,col,sty='serif'):
    d.text((x,y),t,font=font(sty,sz),fill=C(col),stroke_width=0)
def line(points,c,w=1):d.line(points,fill=C(c),width=w,joint='curve')
def poly(points,c):d.polygon(points,fill=C(c))
def ell(box,c):d.ellipse(box,fill=C(c))
def rect(box,c):d.rectangle(box,fill=C(c))
def grad(box,c1,c2):
    x,y,x1,y1=box
    for j in range(y,y1+1):line((x,j,x1,j),lerp(c1,c2,(j-y)/max(1,y1-y)),1)
def ridges(base,h,col,phase,rough=.9):
    pts=[]
    for x in range(-5,N+7,3):
        k=x/N
        z=math.sin(k*5+phase)*.51+math.sin(k*12+phase*1.37)*.26+math.sin(k*35-phase)*.105+math.sin(k*83+phase)*.055+math.sin(k*173-phase*1.9)*.023
        pts.append((x,base+h*z*rng.uniform(1-.015*rough,1+.015*rough)))
    poly([(-5,N)]+pts+[(N+5,N)],col)
    return pts
def birds(x,y,n,col,s=1):
    for j in range(n):
        xx=x+j*13*s+rng.random()*13*s;yy=y+12*s*math.sin(j*.7)+rng.random()*7*s
        line([(xx-5*s,yy-2*s),(xx,yy),(xx+5*s,yy-4*s)],col,max(1,int(s*1.5)))
def pines(y,n,cs,low,high):
    for j in range(n):
        x=rng.uniform(-30,750); h=rng.uniform(low,high);c=rng.choice(cs)
        yy=y+20*math.sin(x*.025)+rng.uniform(-10,16)
        line((x,yy-h,x,yy+5),c,2)
        for a in [.12,.27,.43,.59,.72]:
            w=h*.22*a+.7
            poly([(x,yy-h*(1-a+.15)),(x+w,yy-h*(1-a-.2)),(x-w,yy-h*(1-a-.2))],c)
def grain(img,idx):
    a=np.asarray(img).astype('float32'); rng2=np.random.default_rng(21+idx)
    n=rng2.normal(0,2.25,(N,N,1)).astype('float32')
    return Image.fromarray(np.clip(a+n,0,255).astype('uint8'))
def lighthouse():
    grad((0,0,N,N),'76B7CB','FADAAC')
    ell((365,111,492,238),'FFE8A5')
    for j in range(26):
        xx=rng.randrange(-170,730); yy=rng.randrange(45,240);xx1=xx+rng.randint(30,150)
        line((xx,yy,xx1,yy-1),'E8D8B6',rng.randrange(1,5))
    ridges(350,55,'7C9B9F',1)
    grad((0,364,N,N),'78A9AE','326579')
    for j in range(430):
        y=rng.uniform(366,N);x=rng.uniform(-10,N);w=rng.uniform(3,19)*(y/N)
        line((x,y,x+w,y),rng.choice(['B6C7B2','599198','93B4A9','D9CDA9']),rng.choice([1,1,2]))
    poly([(385,492),(481,466),(526,407),(617,402),(720,373),(720,720),(370,720)],'43575A')
    poly([(449,480),(528,405),(613,401),(720,373),(720,409),(650,423),(577,432),(508,466)],'A6A46E')
    poly([(544,402),(550,270),(574,270),(586,407)],'FAE1B5')
    for x,y in [(555,296),(557,349)]:rect((x,y,x+4,y+12),'405A60')
    poly([(543,307),(577,307),(579,327),(545,327)],'B55843')
    rect((545,258,578,272),'364C53')
    rect((549,239,573,258),'FDD793');line((552,239,552,258),'344D51',3);line((567,239,567,258),'344D51',2)
    poly([(542,239),(561,227),(579,239)],'554B44');line((561,229,561,219),'394F54',2)
    for j in range(160):
        x=rng.randint(495,719);y=rng.randint(436,719);line((x,y,x+rng.randrange(-8,8),y-rng.randrange(4,16)),rng.choice(['6B7869','7F8766','B3A77A']),2)
    birds(96,236,6,'556B6D')
    txt(54,53,'TIDAL',58,'244D60','bold');txt(56,119,'Observatory',35,'244D60','ital')
def city(tram=False):
    r=(['5C597D','DDA18C','293749','EFB98F','475363'] if tram else ['193859','7E809D','26394D','E7AD78','41536C'])
    grad((0,0,N,N),r[0],r[1]);ell((499,86,569,156),'F2CE9F')
    for layer in range(2):
        x=-14
        while x<N:
            w=rng.randrange(17,58);y=rng.randrange(238+layer*45,432+layer*37)
            col=lerp(r[3],r[2],.72+layer*.15+rng.random()*.07)
            rect((x,y,x+w,545),col)
            if rng.random()>.5:rect((x+w*.2,y-8,x+w*.62,y),col)
            for xx in range(x+5,x+w-3,9):
                for yy in range(y+8,500,15):
                    if rng.random()>.74:rect((xx,yy,xx+2,yy+3),r[3])
            x+=w+2
    rect((0,530,720,720),r[2])
    for x in [125,520]:line((x,90,x,532),r[2],5);line((x-40,122,x+44,122),r[2],4)
    for k in range(3):line([(-10,87+16*k),(120,130+16*k),(345,144+16*k),(523,100+16*k),(730,117+16*k)],r[2],2)
    for j in range(31):
        x=j*27-30
        poly([(x,529),(x+15,529),(x-48,581),(x-60,581)],'182F42')
    rect((-1,511,723,533),'27333E');rect((0,508,720,512),'D9A985')
    poly([(78,487),(145,432),(604,423),(651,451),(649,488),(616,505),(78,506)],'EAC6A1')
    poly([(103,481),(146,444),(594,436),(626,450),(605,475)],'475C69')
    for x in range(157,590,27):poly([(x,442),(x+4,442),(x+2,473),(x-2,473)],'C4B298')
    line((92,490,641,475),r[3],5);line((90,498,634,488),'A57064',3)
    for x in [162,215,513,556]:ell((x,495,x+13,508),'263F4B')
    birds(324,162,5,'BAA7B0')
    txt(45,56,'Last tram' if tram else 'After Hours',52,'F2D4AF','ital')
def koi():
    grad((0,0,N,N),'EEE1C5','D8D6B9')
    for j in range(19):
        x=rng.randint(-50,750); y=rng.randint(25,690);r=rng.randint(20,65)
        for t in (0,8,13):d.arc((x-r-t,y-r*.38-t*.3,x+r+t,y+r*.38+t*.3),4,255,fill=C('A8B9AE'),width=1)
    def fish(cx,cy,angle,fac,base,spots):
        def tr(p):
            x,y=p;x*=fac;y*=fac
            return (cx+x*math.cos(angle)-y*math.sin(angle),cy+x*math.sin(angle)+y*math.cos(angle))
        def P(ps,c):poly([tr(p) for p in ps],c)
        P([(-54,49),(-90,65),(-122,54),(-100,45),(-83,36),(-112,29),(-129,15),(-93,19),(-59,29)],base)
        for sx,sy,di in [(-8,18,-1),(12,4,1)]:P([(sx,sy),(sx-32,sy+di*32),(sx-22,sy+di*44),(sx+14,sy+di*11)],base)
        P([(-65,42),(-47,13),(-26,-9),(8,-26),(45,-32),(72,-22),(84,-5),(76,14),(55,22),(24,23),(-9,26),(-38,36),(-61,48)],base)
        for ps in [[(55,-28),(74,-19),(76,-6),(61,2),(42,-6),(35,-17)],[(5,-22),(27,-27),(32,-10),(19,3),(14,15),(-6,18),(-15,5)], [(-34,6),(-20,-4),(-19,11),(-30,23),(-45,28),(-49,21)]]:P(ps,spots)
        for pts in [[(-32,11),(-12,-7),(11,-16)],[(26,-14),(40,-18),(53,-17)]]:line([tr(p) for p in pts],'C0A58E',2)
        x,y=tr((68,-13));ell((x-2.7,y-2.7,x+2.7,y+2.7),'283F41')
    fish(310,264,-.45,1.70,'FFFADE','C35B43');fish(484,413,2.37,1.25,'E4D6B9','344C53');fish(146,504,.08,.83,'FFEACA','D57853')
    for x,y in [(55,35),(694,629)]:
        for j in range(17):
            xx=x+rng.randrange(-60,60); yy=y+rng.randrange(-35,30);h=rng.randrange(60,159)
            line((xx,yy,xx+18,yy+h),'638979',3);poly([(xx+13,yy+h*.7),(xx-1,yy+h*.38),(xx-7,yy+h*.24),(xx+2,yy+h*.56)],'668B70')
    txt(465,39,'KOI',69,'495F53','bold');txt(470,120,'pond studies',22,'495F53','ital')
def glass():
    grad((0,0,N,N),'96BEAF','D7D2A1');ell((128,106,343,321),'FBE4B2')
    for j in range(430):
        x=rng.randint(-80,800);y=rng.randint(-120,430);r=rng.randint(4,36)
        if y>30+55*math.cos(x/85.)+((x-340)/15.)**2*.27:continue
        ell((x-r*1.45,y-r,x+r*1.45,y+r),rng.choice(['5D8873','92A479','7A9975','AEC18C','6D9179']))
    for x,y in [(61,180),(331,148),(627,131)]:line((x,y,x+19,505),'718E75',9)
    poly([(165,385),(350,278),(544,362),(547,518),(174,525)],'B3C6AB')
    for pts in [[(163,385),(348,273),(550,363)],[(166,386),(550,365)],[(169,527),(546,512)],[(349,278),(357,518)]]:line(pts,'527E77',6)
    for x in range(210,529,48):line((x,382,x+3,514),'739389',3)
    rect((360,394,411,514),'7B9D83')
    poly([(0,493),(150,472),(388,554),(720,451),(720,720),(0,720)],'679976')
    for j in range(660):
        x=rng.randrange(-5,735); y=rng.randrange(487,755);r=rng.randrange(1,7)*(y-320)/260
        line((x,y+8,x+3,y-7),'628B73',1)
        ell((x-r,y-r*.56,x+r,y+r*.56),rng.choice(['F4C86A','FFE39B','C5BA61','D79B55','85A66D']))
    txt(42,56,'Solarium',50,'FAF0D8','ital')
def ridge():
    grad((0,0,N,N),'D5B9AF','ECDCB5');ell((91,113,198,220),'F6E5AF')
    for base,h,c,ph in [(335,149,'9099A5',2),(391,139,'7C98A6',5),(405,110,'5E8994',4),(478,93,'527E83',1)]:ridges(base,h,c,ph)
    grad((0,468,N,N),'7DA8A0','356B72')
    for j in range(520):
        y=rng.uniform(473,N);x=rng.uniform(-35,740);w=rng.uniform(2,36);line((x,y,x+w,y),rng.choice(['82A9A3','608F92','A7BBB0','628A87']))
    poly([(0,399),(98,422),(157,446),(199,477),(74,499),(0,510)],'457374')
    pines(456,67,['396466','598078'],29,131)
    birds(480,139,5,'718088');txt(389,65,'RIDGELINE',37,'536775','bold')
def botanica():
    grad((0,0,N,N),'EAD9B8','C5CCA6')
    for j in range(35):
        x=rng.uniform(-90,665);y=rng.uniform(180,780);h=rng.uniform(78,259);dx=rng.uniform(3,77)
        line([(x,y+55),(x+dx*.35,y-h*.25),(x+dx,y-h)],rng.choice(['577C64','547764','789174']),3)
        for k in range(3):
            ax=x+dx*.33+k*dx*.16;ay=y-h*k*.22
            poly([(ax,ay),(ax-28,ay-11),(ax-37,ay-34),(ax-13,ay-24)],'719072')
        x+=dx;y-=h
        r=rng.uniform(8,26)
        for q in range(8):
            phi=q*math.pi/4;xx=x+r*.62*math.cos(phi);yy=y+r*.62*math.sin(phi)
            ell((xx-r*.43,yy-r*.40,xx+r*.43,yy+r*.40),rng.choice(['D99955','E6AF5D','F4C975','E6B868']))
        ell((x-r*.23,y-r*.23,x+r*.23,y+r*.23),'877242')
    txt(40,54,'Marigold',55,'40624E','ital')
def studio(i):
    if i==6:
        grad((0,0,N,N),'7AABB9','F5C49C');ridges(530,188,'8A9697',2);ridges(588,178,'687E86',6)
        for j in range(34):
            x=rng.randrange(-53,734);y=rng.randrange(56,318)
            d.arc((x-25,y,x+64,y+22),196,341,fill=C('E6CBAF'),width=4)
        for x,y,s in [(355,308,1.5),(220,232,.55),(511,378,.49)]:
            poly([(x-84*s,y+36*s),(x+92*s,y-57*s),(x+34*s,y+52*s),(x+4*s,y+14*s)],'F9EFDE')
            poly([(x-84*s,y+36*s),(x+92*s,y-57*s),(x+4*s,y+14*s)],'D4DCD2')
            poly([(x+4*s,y+14*s),(x+34*s,y+52*s),(x+21*s,y+23*s)],'8AA1AA')
        txt(43,68,'Paper Wings',45,'FCF0D8','ital')
    elif i==7:
        grad((0,0,N,N),'CE8F76','E4AD87')
        for j in range(15):line((-20,300+j*25,750,158+j*25),'BE8E77',2)
        d.rounded_rectangle((112,193,613,485),24,fill=C('254753'));d.rounded_rectangle((127,207,599,470),16,fill=C('DDC6A6'))
        rect((144,233,580,265),'49676C')
        for xx in range(155,574,11):line((xx,240,xx,252 if xx%3==0 else 247),'D9D6B9',1)
        txt(156,273,'W H A L E   A U D I O   /   A M',12,'4B6160','mono')
        for x in (206,505):
            ell((x-55,332-55,x+55,332+55),'637772')
            for k in range(70):
                a=rng.random()*6.28;rr=rng.uniform(4,48);xx=x+math.cos(a)*rr;yy=332+math.sin(a)*rr;ell((xx-1,yy-1,xx+1,yy+1),'394F52')
        rect((281,304,425,384),'42585B')
        for j in range(8):rect((268+j*24,422,285+j*24,444),rng.choice(['A97365','879893','B8A98E']))
        txt(44,52,'Echo Machine',53,'364B4E','bold')
    elif i==8:
        grad((0,0,N,N),'A2C5B7','E4D9AD')
        poly([(0,480),(720,397),(720,720),(0,720)],'A6AF8E')
        for j in range(25):
            x=rng.randrange(-45,739);y=rng.randrange(430,754);line((x,y,x+75,y-7),'99A489',2)
        poly([(220,194),(490,193),(459,540),(249,566)],'83AEA5');poly([(240,272),(473,265),(444,528),(262,550)],'B7D7A4')
        for j in range(65):
            x=rng.randint(270,438);y=rng.randint(303,514);r=rng.randint(1,5);d.ellipse((x-r,y-r,x+r,y+r),outline=C('E3E8B7'),width=2)
        d.ellipse((215,176,495,220),outline=C('E7EFDA'),width=5)
        line((341,297,402,105,448,84),'E9B098',10)
        for j in range(3):
            x=258+j*32;y=207+j*17;poly([(x,y),(x-37,y-58),(x-10,y-48),(x+5,y-9)],'678C64')
        txt(44,52,'Mint Soda',57,'4D7664','ital')
    else:
        grad((0,0,N,N),'89B6C7','E9CDC1');ridges(321,85,'929DA7',2);grad((0,350,N,N),'80AFBB','487F90')
        for j in range(560):
            x=rng.randint(-20,729);y=rng.randint(354,750);line((x,y,x+rng.randrange(3,28),y-rng.randrange(1,5)),rng.choice(['94BABA','5B939F','77A8AF','BFD1C8']),1)
        line((380,180,380,486),'485C65',4);poly([(375,198),(251,441),(375,414)],'F2D5B8');poly([(387,212),(493,420),(388,405)],'BF7665')
        poly([(231,453),(505,425),(476,471),(292,498)],'4B6267');line((236,451,496,428),'F1C99F',6)
        birds(59,171,8,'677B85');txt(45,54,'PACIFIC LINE',35,'355D6B','bold')
for i,name in enumerate(names):
    rng=random.Random(100+i*7)
    im=Image.new('RGB',(N,N));d=ID.Draw(im)
    if i==0:lighthouse()
    elif i in (1,11):city(i==11)
    elif i in (2,10):koi()
    elif i==3:glass()
    elif i==4:ridge()
    elif i==5:botanica()
    else:studio(i)
    # Set only the sleeve imprint; the music interface itself adds no mock content.
    txt(44,16,'WHL  /  '+str(i+1).zfill(2)+'     FIELD RECORDINGS',13,('E6DFCA' if i in (1,11) else '526D70'),'mono')
    im=grain(im,i);im.save(out/f'{i:02}.jpg',quality=88,subsampling=0,optimize=True)
print('Wrote',len(names),'original illustrated sample sleeves.')

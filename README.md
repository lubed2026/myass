# myass

#### 介绍
go开发的汇编器，目前仅支持静态汇编，动态库还不支持。

#### 使用说明

1.编译

```
cd bin
go build myass.go
```

2.使用

```
myass -f elf、elf32、elf64、win64 -o ./ -s xxx.s
```
-f 是汇编的格式：elf （ELF64位可执行）elf32(ELF32位可重定位) elf64(ELF64位可重定位) win64(COFF格式)
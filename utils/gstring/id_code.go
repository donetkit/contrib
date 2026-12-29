package gstring

// https://github.com/Zoelov/IDToCode

import (
	"errors"
	"math"
	"strconv"
	"strings"
)

const baseCodeStr = "0123456789ABCDEFGHJKLMNPQRSTUVWXYZ"

// GenCodeBase34 encodes the full uint64 range with a minimum of six digits.
func GenCodeBase34(id uint64) []byte {
	var buf [13]byte
	i := len(buf)
	for id != 0 || i > len(buf)-6 {
		i--
		buf[i] = baseCodeStr[id%34]
		id /= 34
	}
	return buf[i:]
}

func CodeToIDBase34(code []byte) (uint64, error) {
	if len(code) == 0 {
		return 0, errors.New("empty code")
	}
	var result uint64
	for _, b := range code {
		digit := strings.IndexByte(baseCodeStr, b)
		if digit < 0 {
			return 0, errors.New("invalid base34 digit")
		}
		if result > (math.MaxUint64-uint64(digit))/34 {
			return 0, errors.New("base34 value overflows uint64")
		}
		result = result*34 + uint64(digit)
	}
	return result, nil
}

// Reverse reverses decimal digits and returns x if the result overflows.
func Reverse(x int64) int64 {
	digits := []byte(strconv.FormatInt(x, 10))
	left := 0
	if x < 0 {
		left = 1
	}
	for right := len(digits) - 1; left < right; left, right = left+1, right-1 {
		digits[left], digits[right] = digits[right], digits[left]
	}
	n, err := strconv.ParseInt(string(digits), 10, 64)
	if err != nil {
		return x
	}
	return n
}

// Legacy codes are at most 13 digits. A 14-digit, zero-padded direct
// encoding preserves IDs that lose digits on decimal reversal.
const directWidth = 14

func GenCodeReverse(id int64) string {
	reversed := Reverse(id)
	if Reverse(reversed) == id && (id == 0 || id%10 != 0) {
		return string(GenCodeBase34(uint64(reversed)))
	}
	digits := string(GenCodeBase34(uint64(id)))
	return strings.Repeat("0", directWidth-len(digits)) + digits
}

func CodeToIDReverse(code string) (int64, error) {
	n, err := CodeToIDBase34([]byte(code))
	if err != nil {
		return 0, err
	}
	if len(code) == directWidth && code[0] == '0' {
		return int64(n), nil
	}
	return Reverse(int64(n)), nil
}

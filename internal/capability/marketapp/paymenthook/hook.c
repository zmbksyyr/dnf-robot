/* Game ELF da417c5e...: cdecl i386, original billing connection and mutex.
 * Only the five gold-auction call sites use these entries. */
typedef unsigned long long u64;
typedef _Bool boolean;
typedef struct { unsigned type; u64 id __attribute__((packed)); } Bill;
typedef struct { unsigned price; u64 auction __attribute__((packed)); unsigned fee; Bill purchase, commission; } Info;
_Static_assert(sizeof(Bill)==12 && sizeof(Info)==40, "game billing layout");

#define FN(address, result, ...) ((result (*)(__VA_ARGS__))(address))
#define ENTRY __attribute__((force_align_arg_pointer, visibility("hidden")))

static void *billing_cash(void) {
    void *helper=*(void **)0x0941f734;
    void *manager=(*(void *(**)(void *))(*(char **)helper+0x3c))(helper);
    return FN(0x0817a2ee, void *, void *)(manager);
}

static int payment(void *cash, u64 purchase, u64 fee, int operation) {
    void *guard;
    char *db=(char *)cash+8;
    int error=16;
    FN(0x0810544c, void, void *, void *)(&guard,(char *)cash+0x42094);
    boolean ok=FN(0x083f41c0, boolean, void *, const char *, ...)(db,"SET @robot_auction_error=16");
    if (ok) ok=FN(0x083f4326, boolean, void *, boolean)(db,1);
    if (ok) {
        if (operation==2)
            ok=FN(0x083f41c0, boolean, void *, const char *, ...)(db,
                "CALL taiwan_billing.robot_auction_hold_v1(%llu,%llu,@robot_auction_error)",purchase,fee);
        else
            ok=FN(0x083f41c0, boolean, void *, const char *, ...)(db,
                "CALL taiwan_billing.robot_auction_finish_v1(%llu,%d,@robot_auction_error)",purchase,operation);
    }
    if (ok) ok=FN(0x083f4326, boolean, void *, boolean)(db,1);
    if (ok) ok=FN(0x083f41c0, boolean, void *, const char *, ...)(db,"SELECT @robot_auction_error");
    if (ok) ok=FN(0x083f4326, boolean, void *, boolean)(db,1);
    if (ok) ok=FN(0x083f44bc, boolean, void *)(db);
    if (ok) ok=FN(0x0811692c, boolean, void *, int, int *)(db,0,&error);
    FN(0x08105468, void, void *)(&guard);
    return ok ? error : 16;
}

ENTRY int confirm_hook(void *cash, const Bill *bill) {
    return payment(cash,bill->id,0,1);
}

ENTRY int cancel_hook(void *cash, const Bill *bill) {
    return bill->id ? payment(cash,bill->id,0,0) : 0;
}

ENTRY boolean buy_hook(void *vending, void *user, Info *info, int amount, boolean vip, int rate) {
    info->purchase=(Bill){0};
    info->commission=(Bill){0};
    boolean bought=FN(0x08175c5c, boolean, void *, void *, Info *, int, boolean, int)(vending,user,info,amount,vip,rate);
    void *cash=billing_cash();
    if (bought && payment(cash,info->purchase.id,info->commission.id,2)==0) return 1;
    /* No point request was sent, so cancelling a possibly committed hold is safe.
     * A partial original purchase is cancelled through the same SQL fallback. */
    cancel_hook(cash,&info->purchase);
    cancel_hook(cash,&info->commission);
    return 0;
}

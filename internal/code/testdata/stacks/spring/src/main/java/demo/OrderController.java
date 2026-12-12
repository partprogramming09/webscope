package demo;

import jakarta.validation.Valid;
import org.springframework.web.bind.annotation.*;

@RestController
@RequestMapping("/api/orders")
public class OrderController {
    private final OrderRepository orders;

    public OrderController(OrderRepository orders) {
        this.orders = orders;
    }

    // @GetMapping("/commented")
    @GetMapping("/{id:[0-9]+}")
    public Order getOne(@PathVariable Long id) {
        return orders.findById(id).orElseThrow();
    }

    @PostMapping
    public Order create(@Valid @RequestBody OrderRequest req) {
        Order o = new Order();
        o.setTotal(req.total);
        return orders.save(o);
    }

    @DeleteMapping(path = {"/a", "/b"})
    public void deleteBoth() {}

    @RequestMapping(value = "/ping", method = RequestMethod.GET)
    public String ping() {
        return "ok";
    }
}
